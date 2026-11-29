package mcpserver

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/veermshah/cambrian/internal/api"
)

const testKey = "test-key-not-a-secret"

// liveFixture runs the real API server (internal/api) over an in-memory
// store, with API-key auth on, and returns its base URL.
func liveFixture(t *testing.T) string {
	t.Helper()
	day := func(n int) time.Time { return time.Date(2026, 9, n, 0, 0, 0, 0, time.UTC) }
	st := api.NewMemoryStore()
	st.Agents = []api.AgentSummary{
		{ID: "a1", Name: "Pikaia serena", Chain: "base", TaskType: "liquidation_hunting", Status: "active", Generation: 0,
			CapitalUSD: 1000, TotalPnLUSD: 71.8, TotalTrades: 16, StrategyModel: "claude-sonnet-5-5", CreatedAt: day(1)},
		{ID: "a2", Name: "Pikaia regalis", Chain: "base", TaskType: "liquidation_hunting", Status: "killed", Generation: 1,
			CapitalUSD: 500, TotalPnLUSD: -12.5, TotalTrades: 4, StrategyModel: "claude-sonnet-5-5", CreatedAt: day(3)},
		{ID: "a3", Name: "Waptia ignea", Chain: "solana", TaskType: "momentum", Status: "active", Generation: 0,
			CapitalUSD: 1000, TotalPnLUSD: 20, TotalTrades: 9, StrategyModel: "claude-haiku-5-5", CreatedAt: day(1)},
		{ID: "a4", Name: "Pikaia mixta", Chain: "base", TaskType: "liquidation_hunting", Status: "active", Generation: 1,
			CapitalUSD: 500, TotalPnLUSD: 3, TotalTrades: 2, StrategyModel: "claude-sonnet-5-5", CreatedAt: day(4)},
	}
	st.AgentDetails = map[string]api.AgentDetail{
		"a1": {AgentSummary: st.Agents[0], StrategistPrompt: "Liquidate carefully.", StrategyConfig: map[string]any{"min_profit_usd": 0.5},
			BanditPolicies: []string{"default"}, LearnedRules: []any{map[string]any{"id": "r1", "text": "Skip dust loans.", "confidence": 0.7}}},
		"a2": {AgentSummary: st.Agents[1], StrategistPrompt: "Liquidate carefully.", StrategyConfig: map[string]any{"min_profit_usd": 6.3}},
	}
	st.Lineage = []api.LineageNode{
		{AgentID: "a1", Name: "Pikaia serena"},
		{AgentID: "a2", Name: "Pikaia regalis", ParentIDs: []string{"a1"}, EvolutionType: "mutation"},
		{AgentID: "a3", Name: "Waptia ignea"},
		{AgentID: "a4", Name: "Pikaia mixta", ParentIDs: []string{"a1", "a3"}, EvolutionType: "crossover"},
	}
	for n := 1; n <= 5; n++ {
		st.Epochs = append(st.Epochs, api.EpochRow{ID: "e", EpochNumber: n, StartedAt: day(n), EndedAt: day(n).Add(23 * time.Hour),
			TotalAgents: 4, TotalPnLUSD: float64(n), TotalLLMCostUSD: 0.1, MarketRegime: "chop"})
	}
	st.Postmortems = []api.PostmortemRow{{ID: "pm1", AgentID: "a2", AgentName: "Pikaia regalis", LifespanEpochs: 3,
		TotalPnLUSD: -12.5, TotalLLMCostUSD: 0.2, FailureCategory: "consecutive_losing_epochs",
		LessonsSummary: "Raised its profit bar so high it stopped trading.", Lessons: []any{"Do not price yourself out of every race."},
		CreatedAt: day(5).Add(2 * time.Hour)}}
	st.Offspring = []api.OffspringRow{
		{ID: "o1", ProposingAgentID: "a1", Rationale: "Tighter bar.", Status: "materialized", CreatedChildID: "a2",
			QualityVerdict: "Sane config.", BullCase: "Cheaper.", BearCase: "Overfit.", AdversarialSynthesis: "Go.", CreatedAt: day(2)},
		{ID: "o2", ProposingAgentID: "a1", Rationale: "Even tighter.", Status: "rejected", RejectionReason: "bear case too strong", CreatedAt: day(4)},
	}
	st.Evolution = []api.EvolutionEvent{
		{ChildID: "a2", ChildName: "Pikaia regalis", ParentID: "a1", ParentName: "Pikaia serena", EvolutionMethod: "mutation",
			Mutations: []string{"min_profit_usd 0.5 -> 6.3"}, CreatedAt: day(3)},
		{ChildID: "a4", ChildName: "Pikaia mixta", ParentID: "a1", ParentName: "Pikaia serena", SecondParentID: "a3",
			EvolutionMethod: "crossover", CreatedAt: day(4)},
	}
	srv, err := api.NewServer(api.ServerConfig{Store: st, AuthRequired: true, APIKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Engine())
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestLiveSourceAgainstRealAPI(t *testing.T) {
	src, err := NewLiveSource(liveFixture(t), testKey)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(src.Describe(), testKey) {
		t.Fatal("Describe leaks the API key")
	}
	b, err := src.Load(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	v := newRunView(b)
	dead := v.byID["a2"]
	if dead.Status != "dead" || dead.DeathEpoch == nil || *dead.DeathEpoch != 5 || deref(dead.CauseOfDeath) != "consecutive_losing_epochs" {
		t.Fatalf("postmortem not applied: %+v", dead)
	}
	if dead.BirthEpoch != 3 || deref(dead.ParentID) != "a1" {
		t.Errorf("birth/parent wrong: birth e%d parent %s", dead.BirthEpoch, deref(dead.ParentID))
	}
	if x := v.byID["a4"]; deref(x.SecondParentID) != "a3" || x.Origin != "crossover" {
		t.Errorf("crossover not mapped: %+v", x)
	}
	if g := v.byID["a1"].Genome; g.StrategistPrompt == "" || len(g.LearnedRules) != 1 || g.LearnedRules[0].Text != "Skip dust loans." {
		t.Errorf("agent detail not merged: %+v", g)
	}

	// The tools work unchanged on live data.
	s := &server{src: src}
	ctx := context.Background()
	res, _, err := s.whyDidItDie(ctx, nil, AgentIn{Agent: "pikaia regalis"})
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, textOf(t, res), []string{"died in epoch 5 (chop market): consecutive losing epochs",
		"Obituary: Raised its profit bar", "Do not price yourself out"}, nil)

	res, _, err = s.lineage(ctx, nil, LineageIn{Agent: "Pikaia serena"})
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, textOf(t, res), []string{"Pikaia regalis (a2)", "Pikaia mixta (a4)", "crossover with Waptia ignea"}, nil)

	res, out, err := s.proposalTrail(ctx, nil, TrailIn{Agent: "Pikaia regalis"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Focus == nil || out.Focus.Proposal.ID != "o1" {
		t.Fatalf("birth proposal not found: %+v", out)
	}
	assertText(t, textOf(t, res), []string{"quality       passed", "Bull: Cheaper."}, nil)

	res, _, err = s.proposalTrail(ctx, nil, TrailIn{ProposalID: "o2"})
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, textOf(t, res), []string{"bear case too strong"}, nil)

	res, _, err = s.runSummary(ctx, nil, RunIn{})
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, textOf(t, res), []string{"[live]", "4 agents: 3 active, 1 dead", "not exposed by the API"}, nil)

	res, _, err = s.recentEvents(ctx, nil, EventsIn{Type: "decision"})
	if err != nil {
		t.Fatal(err)
	}
	assertText(t, textOf(t, res), []string{"does not include strategist decisions"}, nil)

	if _, err := src.Load(ctx, "sim-7-offline"); err == nil {
		t.Error("live source should refuse other run ids")
	}
}

func TestLiveSourceBadKey(t *testing.T) {
	src, err := NewLiveSource(liveFixture(t), "wrong-key-value")
	if err != nil {
		t.Fatal(err)
	}
	_, err = src.Load(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "CAMBRIAN_API_KEY") {
		t.Fatalf("want a 401 error naming CAMBRIAN_API_KEY, got %v", err)
	}
	if strings.Contains(err.Error(), "wrong-key-value") {
		t.Fatal("error leaks the API key")
	}
}

func TestNewLiveSourceValidation(t *testing.T) {
	cases := []struct{ url, key, errHas string }{
		{"", "k", "must be http"},
		{"ftp://x", "k", "must be http"},
		{"http://localhost:8080", "", "key is empty"},
		{"https://user:pw@swarm.example.com/", "k", ""},
	}
	for _, c := range cases {
		s, err := NewLiveSource(c.url, c.key)
		if c.errHas == "" {
			if err != nil {
				t.Errorf("%q: %v", c.url, err)
			} else if strings.Contains(s.Describe(), "pw") {
				t.Errorf("Describe leaks URL credentials: %s", s.Describe())
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.errHas) {
			t.Errorf("%q/%q: want %q, got %v", c.url, c.key, c.errHas, err)
		}
	}
}

// TestLiveWireTypesInSync checks every field the live source decodes
// exists in the API's response types, so a rename in internal/api fails
// here instead of silently dropping data.
func TestLiveWireTypesInSync(t *testing.T) {
	pairs := []struct {
		ours, theirs any
	}{
		{liveAgent{}, api.AgentSummary{}},
		{liveAgentDetail{}, api.AgentDetail{}},
		{liveEpoch{}, api.EpochRow{}},
		{liveLineage{}, api.LineageNode{}},
		{livePostmortem{}, api.PostmortemRow{}},
		{liveOffspring{}, api.OffspringRow{}},
		{liveEvolution{}, api.EvolutionEvent{}},
	}
	for _, p := range pairs {
		have := jsonFields(reflect.TypeOf(p.theirs))
		for name := range jsonFields(reflect.TypeOf(p.ours)) {
			if !have[name] {
				t.Errorf("%T decodes %q but %T has no such field", p.ours, name, p.theirs)
			}
		}
	}
}

func jsonFields(t reflect.Type) map[string]bool {
	out := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous {
			for k := range jsonFields(f.Type) {
				out[k] = true
			}
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}
