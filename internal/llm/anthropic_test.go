package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// capturedRequest is the subset of the Messages request body the tests
// assert on.
type capturedRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	System    []struct {
		Text         string          `json:"text"`
		CacheControl json.RawMessage `json:"cache_control"`
	} `json:"system"`
	Messages []struct {
		Role    string `json:"role"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"messages"`
	OutputConfig *struct {
		Effort string `json:"effort"`
	} `json:"output_config"`
	Fallbacks json.RawMessage `json:"fallbacks"`
}

func newTestServer(t *testing.T, reply string, got *capturedRequest, headers *http.Header) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/v1/messages") {
			t.Errorf("path = %q, want .../v1/messages", r.URL.Path)
		}
		if headers != nil {
			*headers = r.Header.Clone()
		}
		body, _ := io.ReadAll(r.Body)
		if got != nil {
			if err := json.Unmarshal(body, got); err != nil {
				t.Fatalf("decode request: %v", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
}

func TestAnthropicCompleteSuccess(t *testing.T) {
	var req capturedRequest
	var hdr http.Header
	srv := newTestServer(t, `{
		"id": "msg_1", "type": "message", "role": "assistant",
		"content": [{"type": "text", "text": "yes, with stop loss"}],
		"model": "claude-haiku-4-5-20251001", "stop_reason": "end_turn",
		"usage": {"input_tokens": 1500, "output_tokens": 200}
	}`, &req, &hdr)
	defer srv.Close()

	c, err := NewAnthropicClient("test-key", "claude-haiku-4-5-20251001")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	c.WithBaseURL(srv.URL)

	got, err := c.Complete(context.Background(), "you are a strategist", "go long ETH?", 256)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if hdr.Get("x-api-key") != "test-key" && hdr.Get("Authorization") != "Bearer test-key" {
		t.Errorf("api key not sent: x-api-key=%q authorization=%q", hdr.Get("x-api-key"), hdr.Get("Authorization"))
	}
	if req.Model != "claude-haiku-4-5-20251001" || req.MaxTokens != 256 {
		t.Errorf("model/max_tokens = %q/%d", req.Model, req.MaxTokens)
	}
	if len(req.System) != 1 || req.System[0].Text != "you are a strategist" || len(req.System[0].CacheControl) == 0 {
		t.Errorf("system = %+v, want one cached block", req.System)
	}
	if len(req.Messages) != 1 || req.Messages[0].Content[0].Text != "go long ETH?" {
		t.Errorf("messages = %+v", req.Messages)
	}
	if req.OutputConfig != nil {
		t.Errorf("older model should not send effort, got %+v", req.OutputConfig)
	}
	if got.Content != "yes, with stop loss" {
		t.Errorf("Content = %q", got.Content)
	}
	if got.InputTokens != 1500 || got.OutputTokens != 200 {
		t.Errorf("tokens = %d/%d", got.InputTokens, got.OutputTokens)
	}
	// 1500 in * $1/1M + 200 out * $5/1M = 0.0015 + 0.001 = 0.0025
	wantCost := 1500*1.0/1_000_000 + 200*5.0/1_000_000
	if math.Abs(got.CostUSD-wantCost) > 1e-9 {
		t.Errorf("CostUSD = %v, want %v", got.CostUSD, wantCost)
	}
	if got.Model != "claude-haiku-4-5-20251001" {
		t.Errorf("Model = %q", got.Model)
	}
}

func TestAnthropicClaude55SendsEffortFallbacksAndThinkingRoom(t *testing.T) {
	var req capturedRequest
	var hdr http.Header
	srv := newTestServer(t, `{
		"id": "msg_2", "type": "message", "role": "assistant",
		"content": [{"type": "thinking", "thinking": "", "signature": "s"}, {"type": "text", "text": "{}"}],
		"model": "claude-sonnet-5-5", "stop_reason": "end_turn",
		"usage": {"input_tokens": 100, "output_tokens": 50, "cache_read_input_tokens": 2000, "cache_creation_input_tokens": 0}
	}`, &req, &hdr)
	defer srv.Close()

	c, err := NewAnthropicClient("k", "claude-sonnet-5-5")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	c.WithBaseURL(srv.URL)
	got, err := c.Complete(context.Background(), "sys", "hi", 512)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if req.MaxTokens < thinkingFloorTokens {
		t.Errorf("max_tokens = %d, want at least %d for a thinking model", req.MaxTokens, thinkingFloorTokens)
	}
	if req.OutputConfig == nil || req.OutputConfig.Effort != "low" {
		t.Errorf("output_config = %+v, want effort low", req.OutputConfig)
	}
	if string(req.Fallbacks) != `"default"` {
		t.Errorf("fallbacks = %s, want \"default\"", req.Fallbacks)
	}
	if !strings.Contains(hdr.Get("anthropic-beta"), "server-side-fallback") {
		t.Errorf("anthropic-beta = %q", hdr.Get("anthropic-beta"))
	}
	if got.Content != "{}" {
		t.Errorf("Content = %q, thinking blocks must be skipped", got.Content)
	}
	if got.InputTokens != 2100 {
		t.Errorf("InputTokens = %d, want fresh + cached = 2100", got.InputTokens)
	}
	// 100 * $2/1M + 2000 * $2/1M * 0.05 + 50 * $10/1M
	want := 0.0002 + 0.0002 + 0.0005
	if math.Abs(got.CostUSD-want) > 1e-12 {
		t.Errorf("CostUSD = %v, want %v", got.CostUSD, want)
	}
}

func TestAnthropicRefusalIsAnError(t *testing.T) {
	srv := newTestServer(t, `{
		"id": "msg_3", "type": "message", "role": "assistant", "content": [],
		"model": "claude-opus-5-5", "stop_reason": "refusal",
		"stop_details": {"type": "refusal", "category": "cyber", "explanation": "x"},
		"usage": {"input_tokens": 10, "output_tokens": 0}
	}`, nil, nil)
	defer srv.Close()
	c, _ := NewAnthropicClient("k", "claude-opus-5-5")
	c.WithBaseURL(srv.URL)
	_, err := c.Complete(context.Background(), "", "hi", 100)
	if err == nil || !strings.Contains(err.Error(), "declined") {
		t.Fatalf("err = %v, want declined", err)
	}
}

func TestAnthropicAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens too high"}}`)
	}))
	defer srv.Close()
	c, err := NewAnthropicClient("test-key", "claude-haiku-4-5-20251001")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	c.WithBaseURL(srv.URL)
	_, err = c.Complete(context.Background(), "", "hi", 1)
	if err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("err = %v, want status 400", err)
	}
}

func TestAnthropicConcatenatesMultipleTextBlocks(t *testing.T) {
	srv := newTestServer(t, `{
		"id": "msg_4", "type": "message", "role": "assistant",
		"content": [{"type": "text", "text": "first "}, {"type": "text", "text": "second"}],
		"model": "claude-sonnet-4-6", "stop_reason": "end_turn",
		"usage": {"input_tokens": 1, "output_tokens": 2}
	}`, nil, nil)
	defer srv.Close()
	c, err := NewAnthropicClient("k", "claude-sonnet-4-6")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	c.WithBaseURL(srv.URL)
	got, err := c.Complete(context.Background(), "", "hi", 10)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got.Content != "first second" {
		t.Errorf("Content = %q", got.Content)
	}
}

func TestAnthropicSpendCapStopsCalls(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"m","type":"message","role":"assistant",
			"content":[{"type":"text","text":"ok"}],"model":"claude-opus-5-5","stop_reason":"end_turn",
			"usage":{"input_tokens":1000000,"output_tokens":0}}`)
	}))
	defer srv.Close()
	SetSpendCap(5) // one call costs $4
	defer SetSpendCap(DefaultSpendCapUSD)

	c, _ := NewAnthropicClient("k", "claude-opus-5-5")
	c.WithBaseURL(srv.URL)
	for i := 0; i < 2; i++ {
		if _, err := c.Complete(context.Background(), "", "hi", 10); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	_, err := c.Complete(context.Background(), "", "hi", 10)
	if !errors.Is(err, ErrSpendCap) {
		t.Fatalf("err = %v, want ErrSpendCap after $8 of a $5 cap", err)
	}
	if calls != 2 {
		t.Errorf("server saw %d calls, want 2", calls)
	}
}

func TestAnthropicRejectsUnknownModel(t *testing.T) {
	_, err := NewAnthropicClient("k", "claude-not-a-model")
	if err == nil || !strings.Contains(err.Error(), "unknown model") {
		t.Fatalf("err = %v, want unknown model", err)
	}
}

func TestAnthropicRejectsZeroMaxTokens(t *testing.T) {
	c, err := NewAnthropicClient("k", "claude-haiku-4-5-20251001")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	_, err = c.Complete(context.Background(), "", "hi", 0)
	if err == nil || !strings.Contains(err.Error(), "maxTokens") {
		t.Fatalf("err = %v, want maxTokens", err)
	}
}

func TestAnthropicCalculateCost(t *testing.T) {
	c, err := NewAnthropicClient("k", "claude-opus-5-5")
	if err != nil {
		t.Fatalf("NewAnthropicClient: %v", err)
	}
	// 1000 in * $4/1M + 1000 out * $20/1M = 0.004 + 0.02 = 0.024
	got := c.CalculateCost(1000, 1000)
	if math.Abs(got-0.024) > 1e-9 {
		t.Errorf("CalculateCost = %v, want 0.024", got)
	}
}
