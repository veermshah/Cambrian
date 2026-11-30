package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
)

// LiveRunID is the single run a LiveSource exposes.
const LiveRunID = "live"

// LiveSource reads the running swarm through its read-only REST API
// (docs/api.md) and reshapes the answers into a Bundle so every tool
// works the same against live and recorded data. The API does not
// expose strategist decisions, per-epoch equity or archive cells, so
// those parts of the bundle stay empty and the run notes say so.
//
// The API key is sent as X-Api-Key and is never logged, returned in an
// error, or included in Describe.
type LiveSource struct {
	base   *url.URL
	key    string
	client *http.Client
	ttl    time.Duration

	mu     sync.Mutex
	cached *Bundle
	at     time.Time
}

// NewLiveSource returns a source for the swarm API at baseURL.
func NewLiveSource(baseURL, apiKey string) (*LiveSource, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("live API URL must be http(s)://host[:port], got %q", baseURL)
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("live API key is empty (set CAMBRIAN_API_KEY)")
	}
	u.User = nil // never carry credentials in the URL we print
	return &LiveSource{
		base:   u,
		key:    apiKey,
		client: &http.Client{Timeout: 20 * time.Second},
		ttl:    15 * time.Second,
	}, nil
}

// Describe implements Source.
func (s *LiveSource) Describe() string { return "live swarm API at " + s.base.String() }

// ListRuns implements Source.
func (s *LiveSource) ListRuns(ctx context.Context) ([]RunInfo, error) {
	return []RunInfo{{
		ID:        LiveRunID,
		Title:     "Live swarm",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Mode:      "live",
		Brain:     "claude",
	}}, nil
}

// Load implements Source. Results are cached briefly so a burst of tool
// calls does not hammer the API.
func (s *LiveSource) Load(ctx context.Context, id string) (*Bundle, error) {
	if id != "" && !strings.EqualFold(id, LiveRunID) {
		return nil, fmt.Errorf("no run %q; the live source has one run: %q", id, LiveRunID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached != nil && time.Since(s.at) < s.ttl {
		return s.cached, nil
	}
	b, err := s.fetch(ctx)
	if err != nil {
		return nil, err
	}
	s.cached, s.at = b, time.Now()
	return b, nil
}

// Wire shapes. These mirror the subset of internal/api/types.go the
// tools need; liveTypesInSync in the tests checks them against the real
// server.
type (
	liveList[T any] struct {
		Items []T `json:"items"`
	}
	liveAgent struct {
		ID            string    `json:"id"`
		Name          string    `json:"name"`
		Chain         string    `json:"chain"`
		TaskType      string    `json:"task_type"`
		Status        string    `json:"status"`
		Generation    int       `json:"generation"`
		CapitalUSD    float64   `json:"capital_usd"`
		CurrentUSD    float64   `json:"current_usd"`
		TotalPnLUSD   float64   `json:"total_pnl_usd"`
		TotalTrades   int       `json:"total_trades"`
		StrategyModel string    `json:"strategy_model"`
		CreatedAt     time.Time `json:"created_at"`
	}
	liveAgentDetail struct {
		StrategistPrompt string         `json:"strategist_prompt"`
		StrategyConfig   map[string]any `json:"strategy_config"`
		BanditPolicies   []string       `json:"bandit_policies"`
		LearnedRules     []any          `json:"learned_rules"`
	}
	liveEpoch struct {
		EpochNumber         int       `json:"epoch_number"`
		StartedAt           time.Time `json:"started_at"`
		EndedAt             time.Time `json:"ended_at"`
		TotalAgents         int       `json:"total_agents"`
		TotalPnLUSD         float64   `json:"total_pnl_usd"`
		TotalLLMCostUSD     float64   `json:"total_llm_cost_usd"`
		SwarmDiversityScore float64   `json:"swarm_diversity_score"`
		MarketRegime        string    `json:"market_regime"`
	}
	liveLineage struct {
		AgentID       string   `json:"agent_id"`
		ParentIDs     []string `json:"parent_ids"`
		EvolutionType string   `json:"evolution_type"`
	}
	livePostmortem struct {
		AgentID         string    `json:"agent_id"`
		LifespanEpochs  int       `json:"lifespan_epochs"`
		TotalLLMCostUSD float64   `json:"total_llm_cost_usd"`
		FailureCategory string    `json:"failure_category"`
		LessonsSummary  string    `json:"lessons_summary"`
		Lessons         []any     `json:"lessons"`
		CreatedAt       time.Time `json:"created_at"`
	}
	liveOffspring struct {
		ID                   string    `json:"id"`
		ProposingAgentID     string    `json:"proposing_agent_id"`
		Rationale            string    `json:"rationale"`
		QualityVerdict       string    `json:"quality_verdict"`
		BullCase             string    `json:"bull_case"`
		BearCase             string    `json:"bear_case"`
		AdversarialSynthesis string    `json:"adversarial_synthesis"`
		Status               string    `json:"status"`
		RejectionReason      string    `json:"rejection_reason"`
		CreatedChildID       string    `json:"created_child_id"`
		CreatedAt            time.Time `json:"created_at"`
	}
	liveEvolution struct {
		ChildID         string    `json:"child_id"`
		ChildName       string    `json:"child_name"`
		ParentID        string    `json:"parent_id"`
		ParentName      string    `json:"parent_name"`
		SecondParentID  string    `json:"second_parent_id"`
		EvolutionMethod string    `json:"evolution_method"`
		Mutations       []string  `json:"mutations"`
		CreatedAt       time.Time `json:"created_at"`
	}
)

// liveAPIError keeps the HTTP status so callers can tell auth problems
// from missing data. It never contains the API key.
type liveAPIError struct {
	Path   string
	Status int
	Reason string
}

func (e *liveAPIError) Error() string {
	if e.Status == http.StatusUnauthorized {
		return fmt.Sprintf("live API rejected the request to %s (401): check CAMBRIAN_API_KEY", e.Path)
	}
	if e.Reason != "" {
		return fmt.Sprintf("live API %s: HTTP %d: %s", e.Path, e.Status, e.Reason)
	}
	return fmt.Sprintf("live API %s: HTTP %d", e.Path, e.Status)
}

func (s *LiveSource) get(ctx context.Context, path string, q url.Values, out any) error {
	u := s.base.JoinPath(path)
	if len(q) > 0 {
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", s.key)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		// url.Error includes the URL, which never holds the key.
		return fmt.Errorf("live API %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocBytes))
	if err != nil {
		return fmt.Errorf("live API %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		return &liveAPIError{Path: path, Status: resp.StatusCode, Reason: truncate(e.Error, 160)}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("live API %s: decode: %w", path, err)
	}
	return nil
}

func (s *LiveSource) fetch(ctx context.Context) (*Bundle, error) {
	var (
		agents      liveList[liveAgent]
		lineage     liveList[liveLineage]
		epochs      liveList[liveEpoch]
		postmortems liveList[livePostmortem]
		offspring   liveList[liveOffspring]
		evolution   liveList[liveEvolution]
		notesMu     sync.Mutex
		notes       []string
	)
	optional := func(name string, err error) error {
		if err == nil {
			return nil
		}
		var ae *liveAPIError
		if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
			return err
		}
		notesMu.Lock()
		notes = append(notes, fmt.Sprintf("%s unavailable from the live API: %v", name, err))
		notesMu.Unlock()
		return nil
	}
	lim := url.Values{"limit": {"500"}}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return s.get(gctx, "/api/agents", nil, &agents) })
	g.Go(func() error { return optional("lineage", s.get(gctx, "/api/lineage", nil, &lineage)) })
	g.Go(func() error { return optional("epochs", s.get(gctx, "/api/epochs", lim, &epochs)) })
	g.Go(func() error { return optional("postmortems", s.get(gctx, "/api/postmortems", lim, &postmortems)) })
	g.Go(func() error { return optional("offspring proposals", s.get(gctx, "/api/offspring", nil, &offspring)) })
	g.Go(func() error { return optional("evolution history", s.get(gctx, "/api/evolution", lim, &evolution)) })
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Per-agent genomes. Bounded fan-out; a missing detail just leaves
	// that agent's genome empty.
	details := make([]liveAgentDetail, len(agents.Items))
	if len(agents.Items) <= 500 {
		dg, dctx := errgroup.WithContext(ctx)
		dg.SetLimit(8)
		for i, a := range agents.Items {
			dg.Go(func() error {
				err := s.get(dctx, "/api/agents/"+url.PathEscape(a.ID), nil, &details[i])
				var ae *liveAPIError
				if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
					return err
				}
				return nil
			})
		}
		if err := dg.Wait(); err != nil {
			return nil, err
		}
	}

	b := assembleLive(agents.Items, details, lineage.Items, epochs.Items, postmortems.Items, offspring.Items, evolution.Items)
	b.Run.Notes = append(b.Run.Notes,
		"Live data from the swarm REST API. Strategist decisions, per-epoch equity curves and the niche archive are not exposed by the API, so tools that use them have less to show.")
	sort.Strings(notes)
	b.Run.Notes = append(b.Run.Notes, notes...)
	normalize(b)
	return b, nil
}

// assembleLive turns API rows into a Bundle. It is pure so tests can
// drive it directly.
func assembleLive(agents []liveAgent, details []liveAgentDetail, lineage []liveLineage, epochs []liveEpoch,
	postmortems []livePostmortem, offspring []liveOffspring, evolution []liveEvolution) *Bundle {
	b := &Bundle{SchemaVersion: 1}
	b.Run = RunMeta{ID: LiveRunID, Title: "Live swarm", Mode: "live", Brain: "claude", CreatedAt: time.Now().UTC().Format(time.RFC3339)}

	sort.Slice(epochs, func(i, j int) bool { return epochs[i].EpochNumber < epochs[j].EpochNumber })
	epochAt := func(t time.Time) int {
		if t.IsZero() || len(epochs) == 0 {
			return 0
		}
		n := epochs[0].EpochNumber
		for _, e := range epochs {
			if !e.StartedAt.After(t) {
				n = e.EpochNumber
			}
		}
		return n
	}
	for _, e := range epochs {
		b.Epochs = append(b.Epochs, EpochRecord{
			Epoch: e.EpochNumber, Start: iso(e.StartedAt), End: iso(e.EndedAt), Regime: e.MarketRegime,
			Alive: e.TotalAgents, PopulationNetUSD: e.TotalPnLUSD, LLMCostUSD: e.TotalLLMCostUSD, Diversity: e.SwarmDiversityScore,
		})
		b.Run.LLMSpendUSD += e.TotalLLMCostUSD
	}
	b.Run.EpochCount = len(epochs)

	parents := map[string]liveLineage{}
	for _, l := range lineage {
		parents[l.AgentID] = l
	}
	evo := map[string]liveEvolution{}
	for _, e := range evolution {
		evo[e.ChildID] = e
	}
	dead := map[string]livePostmortem{}
	for _, p := range postmortems {
		dead[p.AgentID] = p
	}

	for i, a := range agents {
		rec := &AgentRecord{
			ID: a.ID, Name: a.Name, Status: normalizeStatus(a.Status), TaskType: a.TaskType, Chain: a.Chain,
			Model: a.StrategyModel, Generation: a.Generation, CapitalUSD: a.CapitalUSD, NetPnLUSD: a.TotalPnLUSD,
			TradeCount: a.TotalTrades, BirthEpoch: epochAt(a.CreatedAt), Origin: "seed",
		}
		rec.Niche = a.TaskType + "|" + a.Chain + "|" + a.StrategyModel
		if i < len(details) {
			d := details[i]
			rec.Genome = GenomeView{StrategistPrompt: d.StrategistPrompt, StrategyConfig: d.StrategyConfig, BanditPolicies: d.BanditPolicies}
			for j, r := range d.LearnedRules {
				rec.Genome.LearnedRules = append(rec.Genome.LearnedRules, learnedRuleFromAny(j, r))
			}
		}
		if l, ok := parents[a.ID]; ok && len(l.ParentIDs) > 0 {
			rec.ParentID = strPtr(l.ParentIDs[0])
			if len(l.ParentIDs) > 1 {
				rec.SecondParentID = strPtr(l.ParentIDs[1])
			}
			rec.Origin = "mutation"
			if l.EvolutionType != "" {
				rec.Origin = l.EvolutionType
			}
		}
		if e, ok := evo[a.ID]; ok {
			if rec.ParentID == nil && e.ParentID != "" {
				rec.ParentID = strPtr(e.ParentID)
			}
			if rec.SecondParentID == nil && e.SecondParentID != "" {
				rec.SecondParentID = strPtr(e.SecondParentID)
			}
			if e.EvolutionMethod != "" {
				rec.Origin = e.EvolutionMethod
			}
			if len(e.Mutations) > 0 {
				rec.MutationSummary = strPtr(strings.Join(e.Mutations, "; "))
			}
			b.Events = append(b.Events, RunEvent{Epoch: epochAt(e.CreatedAt), At: iso(e.CreatedAt), Type: "birth", AgentID: strPtr(a.ID),
				Text: fmt.Sprintf("%s born (%s from %s)", a.Name, nonEmpty(e.EvolutionMethod, "evolved"), nonEmpty(e.ParentName, e.ParentID))})
		}
		if p, ok := dead[a.ID]; ok {
			rec.Status = "dead"
			de := epochAt(p.CreatedAt)
			rec.DeathEpoch = &de
			if p.FailureCategory != "" {
				rec.CauseOfDeath = strPtr(p.FailureCategory)
			}
			if p.LessonsSummary != "" {
				rec.Obituary = strPtr(p.LessonsSummary)
			}
			rec.LLMCostUSD = p.TotalLLMCostUSD
			for _, l := range p.Lessons {
				if text := lessonText(l); text != "" {
					b.Lessons = append(b.Lessons, Lesson{Epoch: de, AgentID: a.ID, Category: p.FailureCategory, Text: text})
				}
			}
			b.Events = append(b.Events, RunEvent{Epoch: de, At: iso(p.CreatedAt), Type: "death", AgentID: strPtr(a.ID),
				Text: fmt.Sprintf("%s died (%s), net %s", a.Name, nonEmpty(p.FailureCategory, "unknown cause"), usdSigned(a.TotalPnLUSD))})
		}
		b.Agents = append(b.Agents, rec)
	}

	for _, o := range offspring {
		pr := ProposalRecord{ID: o.ID, Epoch: epochAt(o.CreatedAt), ParentID: o.ProposingAgentID, Method: "mutation", Rationale: o.Rationale}
		switch o.Status {
		case "approved", "materialized":
			pr.Verdict = "approved"
		case "rejected":
			pr.Verdict = "rejected"
		default:
			pr.Verdict = "pending (" + o.Status + ")"
		}
		if o.RejectionReason != "" {
			pr.RejectedAt = strPtr(o.RejectionReason)
		}
		if o.CreatedChildID != "" {
			pr.ChildID = strPtr(o.CreatedChildID)
			if e, ok := evo[o.CreatedChildID]; ok && e.EvolutionMethod != "" {
				pr.Method = e.EvolutionMethod
				if e.SecondParentID != "" {
					pr.SecondParentID = strPtr(e.SecondParentID)
				}
			}
		}
		pr.QualityNote = optStr(o.QualityVerdict)
		pr.BullCase, pr.BearCase, pr.Synthesis = optStr(o.BullCase), optStr(o.BearCase), optStr(o.AdversarialSynthesis)
		b.Proposals = append(b.Proposals, pr)
	}
	sort.SliceStable(b.Events, func(i, j int) bool { return b.Events[i].At < b.Events[j].At })
	return b
}

func normalizeStatus(s string) string {
	switch strings.ToLower(s) {
	case "killed", "dead", "terminated", "retired":
		return "dead"
	case "":
		return "active"
	}
	return strings.ToLower(s)
}

func learnedRuleFromAny(i int, r any) LearnedRuleView {
	switch v := r.(type) {
	case string:
		return LearnedRuleView{ID: fmt.Sprintf("rule-%d", i+1), Text: v}
	case map[string]any:
		lr := LearnedRuleView{ID: fmt.Sprintf("rule-%d", i+1)}
		if s, ok := v["id"].(string); ok {
			lr.ID = s
		}
		for _, k := range []string{"text", "rule", "description"} {
			if s, ok := v[k].(string); ok {
				lr.Text = s
				break
			}
		}
		if c, ok := v["confidence"].(float64); ok {
			lr.Confidence = c
		}
		return lr
	}
	return LearnedRuleView{ID: fmt.Sprintf("rule-%d", i+1), Text: fmt.Sprint(r)}
}

func lessonText(l any) string {
	switch v := l.(type) {
	case string:
		return v
	case map[string]any:
		for _, k := range []string{"text", "lesson", "summary"} {
			if s, ok := v[k].(string); ok {
				return s
			}
		}
	}
	return ""
}

func iso(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func strPtr(s string) *string { return &s }

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
