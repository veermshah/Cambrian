package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// AnthropicClient implements LLMClient on the official Anthropic Go SDK.
//
// Choices made for an agent swarm that pays for its own thinking:
//
//   - The system prompt (the agent's strategist prompt, or an
//     orchestrator role prompt) is marked for prompt caching. Each agent
//     calls with the same system prompt every strategist window, so
//     repeat calls read it from cache at a fraction of the price.
//   - Claude 5.5 models think adaptively and cannot have thinking turned
//     off; effort is the cost dial. Calls default to "low" effort
//     (LLM_EFFORT overrides); callers can raise it with WithEffort.
//   - Opus 5.5 and Sonnet 5.5 requests opt into server-side refusal
//     fallbacks, so a policy decline is re-served by another model inside
//     the same call instead of stalling an agent.
//   - Every call goes through the package spend guard (spend.go), so a
//     runaway swarm cannot spend more than LLM_SPEND_CAP_USD.
type AnthropicClient struct {
	client  anthropic.Client
	apiKey  string
	baseURL string
	model   string
	effort  string
}

var _ LLMClient = (*AnthropicClient)(nil)

// thinkingFloorTokens is the minimum max_tokens sent to models that
// always think: thinking tokens count against max_tokens, so a small cap
// meant for the visible JSON answer would cut the response off. Billing
// is by tokens actually used, so a higher cap costs nothing extra.
const thinkingFloorTokens = 4096

// NewAnthropicClient binds an API key + model. Returns an error if the
// model is not in the rate table: we fail fast rather than silently
// emitting CostUSD=0.
func NewAnthropicClient(apiKey, model string) (*AnthropicClient, error) {
	if apiKey == "" {
		return nil, errors.New("llm/anthropic: api key required")
	}
	if _, ok := modelRates[model]; !ok {
		return nil, fmt.Errorf("llm/anthropic: unknown model %q (no rate)", model)
	}
	c := &AnthropicClient{apiKey: apiKey, model: model}
	if supportsEffort(model) {
		c.effort = defaultEffort()
	}
	c.rebuild()
	return c, nil
}

func (c *AnthropicClient) rebuild() {
	opts := []option.RequestOption{option.WithAPIKey(c.apiKey), option.WithMaxRetries(2)}
	if c.baseURL != "" {
		opts = append(opts, option.WithBaseURL(c.baseURL))
	}
	c.client = anthropic.NewClient(opts...)
}

// WithBaseURL overrides the API endpoint. Tests use it to point at
// httptest.Server; production code should not call it.
func (c *AnthropicClient) WithBaseURL(url string) *AnthropicClient {
	c.baseURL = url
	c.rebuild()
	return c
}

// WithEffort sets the effort level ("low", "medium", "high", "xhigh",
// "max") for models that support it. Ignored for older models.
func (c *AnthropicClient) WithEffort(effort string) *AnthropicClient {
	if supportsEffort(c.model) {
		c.effort = effort
	}
	return c
}

// supportsEffort reports whether the model takes output_config.effort.
// The Claude 5.5 family does; the older models in the rate table are
// kept so genomes seeded before the upgrade still resolve.
func supportsEffort(model string) bool {
	return strings.HasPrefix(model, "claude-") && strings.HasSuffix(model, "-5-5")
}

// alwaysThinks reports whether the model thinks on every request.
func alwaysThinks(model string) bool { return supportsEffort(model) }

// supportsFallbacks reports whether the model accepts server-side
// refusal fallbacks.
func supportsFallbacks(model string) bool {
	return model == "claude-opus-5-5" || model == "claude-sonnet-5-5"
}

func (c *AnthropicClient) Complete(ctx context.Context, system, user string, maxTokens int) (*LLMResponse, error) {
	if maxTokens <= 0 {
		return nil, errors.New("llm/anthropic: maxTokens must be > 0")
	}
	if err := spendGuard.check(); err != nil {
		return nil, err
	}
	if alwaysThinks(c.model) && maxTokens < thinkingFloorTokens {
		maxTokens = thinkingFloorTokens
	}

	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: int64(maxTokens),
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(user)),
		},
	}
	if system != "" {
		params.System = []anthropic.BetaTextBlockParam{{
			Text:         system,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
		}}
	}
	if c.effort != "" {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(c.effort)}
	}
	if supportsFallbacks(c.model) {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}

	resp, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return nil, fmt.Errorf("llm/anthropic: status %d: %s", apiErr.StatusCode, truncateForLog(apiErr.Error(), 256))
		}
		return nil, fmt.Errorf("llm/anthropic: %w", err)
	}

	usage := Usage{
		InputTokens:      int(resp.Usage.InputTokens),
		OutputTokens:     int(resp.Usage.OutputTokens),
		CacheWriteTokens: int(resp.Usage.CacheCreationInputTokens),
		CacheReadTokens:  int(resp.Usage.CacheReadInputTokens),
	}
	// A fallback may have served the request on another model; bill at
	// the rate of the model that actually answered when we know it.
	servedBy := string(resp.Model)
	if _, ok := modelRates[servedBy]; !ok {
		servedBy = c.model
	}
	cost := computeUsageCost(servedBy, usage)
	spendGuard.add(cost)

	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return nil, fmt.Errorf("llm/anthropic: model declined the request (%s)", resp.StopDetails.Category)
	}

	var content strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			content.WriteString(t.Text)
		}
	}
	if resp.StopReason == anthropic.BetaStopReasonMaxTokens && content.Len() == 0 {
		return nil, fmt.Errorf("llm/anthropic: hit max_tokens=%d before any text", maxTokens)
	}

	return &LLMResponse{
		Content: content.String(),
		// InputTokens counts every input token, cached or not, so token
		// accounting keeps one meaning across providers.
		InputTokens:  usage.InputTokens + usage.CacheWriteTokens + usage.CacheReadTokens,
		OutputTokens: usage.OutputTokens,
		CostUSD:      cost,
		Model:        c.model,
	}, nil
}

func (c *AnthropicClient) CalculateCost(inputTokens, outputTokens int) float64 {
	return computeCost(c.model, inputTokens, outputTokens)
}

func truncateForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
