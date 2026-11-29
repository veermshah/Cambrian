package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// textOf extracts the rendered text of a handler result.
func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || len(res.Content) == 0 {
		t.Fatal("handler returned no content")
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func assertText(t *testing.T, text string, want, notWant []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("output missing %q\n---\n%s", w, text)
		}
	}
	for _, w := range notWant {
		if strings.Contains(text, w) {
			t.Errorf("output should not contain %q\n---\n%s", w, text)
		}
	}
	if strings.Contains(text, "\u2014") {
		t.Errorf("output contains an em dash")
	}
	if testing.Verbose() {
		t.Logf("\n%s", text)
	}
}

func TestResolve(t *testing.T) {
	v := simView(t, "")
	cases := []struct {
		query, wantID, errHas string
	}{
		{"ag-006", "ag-006", ""},
		{"AG-006", "ag-006", ""},
		{"6", "ag-006", ""},
		{"Pikaia serena", "ag-006", ""},
		{"pikaia SERENA", "ag-006", ""},
		{"  pikaia   serena ", "ag-006", ""},
		{"serena", "ag-006", ""},
		{"pik ser", "ag-006", ""},
		{"Pikia serena", "ag-006", ""}, // typo
		{"Marrella socialis", "ag-009", ""},
		{"best", "ag-009", ""},
		{"pikaia", "", "matches 4 agents"},
		{"waptia", "", "matches"},
		{"Opabinia", "ag-002", ""},
		{"zzzz", "", "no agent matches"},
		{"", "", "agent is required"},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			a, err := v.resolve(c.query)
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("want error containing %q, got %v (agent %v)", c.errHas, err, a)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.ID != c.wantID {
				t.Fatalf("got %s (%s), want %s", a.ID, a.Name, c.wantID)
			}
		})
	}
}

func TestListRunsTool(t *testing.T) {
	s := testServer(t)
	res, out, err := s.listRuns(context.Background(), nil, ListRunsIn{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Default != "sim-7-offline" || len(out.Runs) != 2 || out.Runs[0].ID != "sim-7-offline" {
		t.Fatalf("unexpected runs: %+v", out)
	}
	assertText(t, textOf(t, res), []string{"2 runs", "* sim-7-offline", "Sample data"}, []string{"/runs/sample.json"})
}

func TestRunSummaryTool(t *testing.T) {
	cases := []struct {
		run   string
		want  []string
		check func(t *testing.T, out RunSummaryOut)
	}{
		{"", []string{"[sim-7-offline]", "22 agents: 15 active, 3 paused, 4 dead", "8 seeds, 14 born (14 mutation, 0 crossover)",
			"Best agent   Marrella socialis (ag-009) +$114.53", "novelty 26", "backtest 26", "significance 5",
			"evolved mean +$6.39, seeds mean +$10.37, buy-and-hold -$0.14", "trailed the seeds by $3.98", "bull e3-9"},
			func(t *testing.T, out RunSummaryOut) {
				if out.Approved != 14 || out.Proposals != 71 || out.BestAgentID != "ag-009" || out.Holdout == nil {
					t.Errorf("bad structured summary: %+v", out)
				}
			}},
		{"sample", []string{"[sample]", "crossover"}, nil},
		{"SAMPLE", []string{"[sample]"}, nil},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.run, func(t *testing.T) {
			res, out, err := s.runSummary(context.Background(), nil, RunIn{Run: c.run})
			if err != nil {
				t.Fatal(err)
			}
			assertText(t, textOf(t, res), c.want, nil)
			if c.check != nil {
				c.check(t, out)
			}
		})
	}
}

func TestLeaderboardTool(t *testing.T) {
	cases := []struct {
		name      string
		in        LeaderboardIn
		wantFirst string
		wantRows  int
		want      []string
		errHas    string
	}{
		{"default net desc", LeaderboardIn{}, "ag-009", 15, []string{"15 of 22 agents", "by net (desc)"}, ""},
		{"dead only", LeaderboardIn{Status: "dead"}, "ag-003", 4, []string{"dead e19", "dead e5"}, ""},
		{"model substring", LeaderboardIn{Model: "opus"}, "ag-009", 2, []string{"model=opus"}, ""},
		{"chain and task", LeaderboardIn{Chain: "base", Task: "liquidation"}, "ag-006", 4, nil, ""},
		{"worst first", LeaderboardIn{Asc: true, Limit: 3}, "ag-018", 3, []string{"(asc)"}, ""},
		{"by trades", LeaderboardIn{Sort: "trades", Limit: 1}, "", 1, []string{"by trades"}, ""},
		{"by name", LeaderboardIn{Sort: "name", Limit: 2}, "ag-001", 2, nil, ""},
		{"lifespan", LeaderboardIn{Sort: "lifespan", Asc: true, Limit: 1}, "ag-008", 1, nil, ""},
		{"no match", LeaderboardIn{Status: "zombie"}, "", 0, []string{"No agents match"}, ""},
		{"bad sort", LeaderboardIn{Sort: "vibes"}, "", 0, nil, "unknown sort"},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.leaderboard(context.Background(), nil, c.in)
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("want error %q, got %v", c.errHas, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Rows) != c.wantRows {
				t.Fatalf("got %d rows, want %d", len(out.Rows), c.wantRows)
			}
			if c.wantFirst != "" && out.Rows[0].ID != c.wantFirst {
				t.Errorf("first row %s, want %s", out.Rows[0].ID, c.wantFirst)
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
}

func TestGetAgentTool(t *testing.T) {
	cases := []struct {
		name string
		in   AgentIn
		want []string
		n    int
	}{
		{"seed with children", AgentIn{Agent: "Pikaia serena"}, []string{
			"Pikaia serena (ag-006), active", "Seed, generation 0", "liquidation_hunting on base with claude-sonnet-5-5",
			"net +$71.82 = gross +$88.15", "3 children: Pikaia regalis (dead e13), Pikaia fulva (dead e16), Pikaia viridis (paused)",
			"min_profit_usd = 0.5335", "Latest strategist decisions (5 of 90)", "rejected offspring proposals"}, 5},
		{"mutant", AgentIn{Agent: "ag-010", Decisions: 2}, []string{"dead since epoch 13", "Mutation of Pikaia serena (ag-006)", "min profit usd 5.556 → 6.309"}, 2},
		{"crossover child in sample", AgentIn{Run: "sample", Agent: "Wiwaxia sparsa"}, []string{"Crossover of", "second parent"}, 5},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.getAgent(context.Background(), nil, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if out.Agent == nil || len(out.RecentDecisions) > c.n {
				t.Fatalf("bad structured output: %d decisions", len(out.RecentDecisions))
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
}

func TestWhyDidItDieTool(t *testing.T) {
	cases := []struct {
		name   string
		agent  string
		dead   bool
		streak int
		want   []string
	}{
		{"costs ate a profitable LP", "Hallucigenia major", true, 5, []string{
			"died in epoch 19 (bull market): consecutive losing epochs",
			"its trades made money (gross +$40.23) but costs of $38.62",
			"lost money in each of its last 5 epochs (e15 to e19)",
			"Peak       $1,005.18 at e14", "Obituary: [offline] Hallucigenia major",
			"[regime mismatch, e19]", "Last strategist decisions (5 of 57)"}},
		{"early momentum death", "Aysheaia minor", true, 0, []string{"died in epoch 5", "Lessons the swarm recorded"}},
		{"child of a living seed", "Pikaia regalis", true, 0, []string{"died in epoch 13", "gen 1"}},
		{"alive agent", "Pikaia serena", false, 0, []string{"is not dead: it is active with net +$71.82",
			"Agents that did die in run sim-7-offline:", "Hallucigenia major (ag-003): e19, consecutive losing epochs"}},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.whyDidItDie(context.Background(), nil, AgentIn{Agent: c.agent})
			if err != nil {
				t.Fatal(err)
			}
			if out.Dead != c.dead {
				t.Fatalf("dead = %v, want %v", out.Dead, c.dead)
			}
			if c.streak > 0 && out.LosingStreak != c.streak {
				t.Errorf("streak = %d, want %d", out.LosingStreak, c.streak)
			}
			if !c.dead && len(out.DeadInRun) != 4 {
				t.Errorf("dead_in_run = %v, want 4 agents", out.DeadInRun)
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
}

func TestLineageTool(t *testing.T) {
	cases := []struct {
		name        string
		in          LineageIn
		ancestors   int
		descendants int
		want        []string
	}{
		{"best agent", LineageIn{Agent: "best"}, 1, 0, []string{"Marrella socialis (ag-009)", "└── Marrella magna (ag-005)  gen 0, seed", "Descendants: none."}},
		{"great-grandchild", LineageIn{Agent: "Waptia agilis"}, 3, 0, []string{
			"Ancestry (3 ancestors, back to Waptia ignea)", "        └── Waptia ignea (ag-007)  gen 0, seed"}},
		{"big clade", LineageIn{Agent: "Waptia ignea"}, 0, 9, []string{
			"Ancestry: none, Waptia ignea is a seed.", "Descendants (9, 9 alive, down to generation 3)",
			"├── Waptia vernalis (ag-011)", "│   ├── Waptia nuda (ag-014)", "│   │   └── Waptia agilis (ag-021)"}},
		{"depth limit", LineageIn{Agent: "Waptia ignea", Depth: 1}, 0, 4, nil},
		{"crossover ancestry", LineageIn{Run: "sample", Agent: "Wiwaxia sparsa"}, 2, -1, []string{"├── parent: ", "└── second parent: "}},
		{"crossover child under second parent", LineageIn{Run: "sample", Agent: "ag-004"}, -1, -1, []string{"Pikaia splendens", "[crossover"}},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.lineage(context.Background(), nil, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if c.ancestors >= 0 && len(out.Ancestors) < c.ancestors {
				t.Errorf("ancestors = %d, want at least %d", len(out.Ancestors), c.ancestors)
			}
			if c.ancestors >= 0 && c.ancestors <= 3 && c.in.Run == "" && len(out.Ancestors) != c.ancestors {
				t.Errorf("ancestors = %d, want %d", len(out.Ancestors), c.ancestors)
			}
			if c.descendants >= 0 && len(out.Descendants) != c.descendants {
				t.Errorf("descendants = %d, want %d", len(out.Descendants), c.descendants)
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
}

func TestProposalTrailTool(t *testing.T) {
	cases := []struct {
		name     string
		in       TrailIn
		gates    map[string]string // gate -> status in the focus proposal
		parented int
		want     []string
		errHas   string
	}{
		{"birth of an approved child", TrailIn{Agent: "Marrella socialis"},
			map[string]string{"novelty": "passed", "quality": "skipped", "adversarial": "skipped", "backtest": "passed", "significance": "passed"},
			9, []string{"prop-ag-005-640151f2", "child +$8.85 vs parent +$8.85 over 1 trade"}, ""},
		{"novelty rejection by id", TrailIn{ProposalID: "prop-ag-006-89c3ffce"},
			map[string]string{"novelty": "rejected", "quality": "not reached", "significance": "not reached"},
			0, []string{"near-duplicate of Pikaia serena"}, ""},
		{"significance rejection by prefix", TrailIn{ProposalID: "prop-ag-004-dbd452"},
			map[string]string{"backtest": "passed", "significance": "rejected"},
			0, []string{"z = -1.12 vs parent"}, ""},
		{"seed as parent", TrailIn{Agent: "Pikaia serena", Limit: 3}, nil, 3, []string{"is a seed", "As a parent:", "older proposals"}, ""},
		{"crossover in sample", TrailIn{Run: "sample", Agent: "Wiwaxia sparsa"}, map[string]string{"novelty": "passed"}, -1, []string{" x "}, ""},
		{"ambiguous prefix", TrailIn{ProposalID: "prop-ag-006"}, nil, 0, nil, "matches"},
		{"unknown id", TrailIn{ProposalID: "prop-nope"}, nil, 0, nil, "no proposal"},
		{"nothing given", TrailIn{}, nil, 0, nil, "pass agent"},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.proposalTrail(context.Background(), nil, c.in)
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("want error %q, got %v", c.errHas, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.gates != nil {
				if out.Focus == nil {
					t.Fatal("no focus proposal")
				}
				got := map[string]string{}
				for _, g := range out.Focus.Gates {
					got[g.Gate] = g.Status
				}
				for g, st := range c.gates {
					if got[g] != st {
						t.Errorf("gate %s = %q, want %q", g, got[g], st)
					}
				}
			}
			if c.parented >= 0 && len(out.Parented) != c.parented {
				t.Errorf("parented rows = %d, want %d", len(out.Parented), c.parented)
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
}

func TestCompareAgentsTool(t *testing.T) {
	cases := []struct {
		name     string
		in       CompareIn
		relation string
		diffs    []string
		want     []string
	}{
		{"parent and child", CompareIn{A: "Pikaia serena", B: "Pikaia regalis"}, "Pikaia regalis is a child of Pikaia serena",
			[]string{"strategist_interval_seconds", "strategy_config.min_profit_usd"}, []string{"At birth (e9), mutation changed from Pikaia serena:"}},
		{"reversed order", CompareIn{A: "Pikaia regalis", B: "Pikaia serena"}, "Pikaia regalis is a child of Pikaia serena", nil, nil},
		{"siblings", CompareIn{A: "Pikaia regalis", B: "Pikaia fulva"}, "siblings, both children of Pikaia serena", nil, nil},
		{"grandparent", CompareIn{A: "Waptia agilis", B: "Waptia vernalis"}, "Waptia vernalis is an ancestor of Waptia agilis (2 generations up)", nil, nil},
		{"cousins", CompareIn{A: "Waptia agilis", B: "Waptia nocturna"}, "nearest common ancestor is Waptia ignea (ag-007)", nil, nil},
		{"different seeds", CompareIn{A: "Pikaia serena", B: "Waptia ignea"}, "unrelated", []string{"model", "task_type", "strategist_prompt"}, []string{"strategist_prompt differs:"}},
		{"same agent", CompareIn{A: "ag-006", B: "Pikaia serena"}, "same agent", nil, []string{"Same agent, nothing to diff."}},
		{"crossover in sample", CompareIn{Run: "sample", A: "Wiwaxia sparsa", B: "ag-005"}, "crossover child of", nil, nil},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.compareAgents(context.Background(), nil, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.Relation, c.relation) {
				t.Errorf("relation %q, want it to contain %q", out.Relation, c.relation)
			}
			fields := map[string]bool{}
			for _, d := range out.Diffs {
				fields[d.Field] = true
			}
			for _, f := range c.diffs {
				if !fields[f] {
					t.Errorf("missing diff on %s (diffs: %v)", f, out.Diffs)
				}
			}
			assertText(t, textOf(t, res), c.want, nil)
		})
	}
	if _, _, err := s.compareAgents(context.Background(), nil, CompareIn{A: "pikaia", B: "ag-001"}); err == nil || !strings.HasPrefix(err.Error(), "a: ") {
		t.Errorf("ambiguous a should fail with an a: prefix, got %v", err)
	}
}

func TestRecentEventsTool(t *testing.T) {
	cases := []struct {
		name    string
		in      EventsIn
		matched int
		want    []string
		notWant []string
		errHas  string
	}{
		{"whole run default", EventsIn{}, 155, []string{"155 events across the run, showing 25 newest", "By type:", "1218 strategist decisions"}, nil, ""},
		{"deaths", EventsIn{Type: "death"}, 4, []string{"4 death events across the run", "Hallucigenia major died"}, []string{"birth"}, ""},
		{"one epoch", EventsIn{Epoch: 19}, -1, []string{"in epoch 19"}, nil, ""},
		{"last epoch alias", EventsIn{Epoch: -1}, -1, []string{"in epoch 30"}, nil, ""},
		{"since", EventsIn{SinceEpoch: 28, Type: "birth"}, 0, []string{"since epoch 28"}, nil, ""},
		{"agent filter", EventsIn{Agent: "Aysheaia minor"}, -1, []string{"for Aysheaia minor (ag-008)"}, nil, ""},
		{"decisions last epoch", EventsIn{Type: "decision"}, 53, []string{"53 strategist decisions by 18 agents in epoch 30",
			"Pikaia serena (ag-006): 3 decisions", "min_profit_usd: 0.4864 -> 0.3891 -> 0.6669 -> 0.5335"}, nil, ""},
		{"decisions one agent all run", EventsIn{Type: "decision", Agent: "Aysheaia minor"}, -1, []string{"by Aysheaia minor (ag-008) across the run"}, nil, ""},
		{"decisions limited", EventsIn{Type: "decision", Limit: 2}, 53, []string{"... 16 more agents"}, nil, ""},
		{"bad type", EventsIn{Type: "explosion"}, 0, nil, nil, "unknown event type"},
		{"bad agent", EventsIn{Agent: "nobody here"}, 0, nil, nil, "no agent matches"},
	}
	s := testServer(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, out, err := s.recentEvents(context.Background(), nil, c.in)
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("want error %q, got %v", c.errHas, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.matched >= 0 && out.Matched != c.matched {
				t.Errorf("matched = %d, want %d", out.Matched, c.matched)
			}
			assertText(t, textOf(t, res), c.want, c.notWant)
		})
	}
}

func TestFormatting(t *testing.T) {
	cases := []struct{ got, want string }{
		{usd(1234.5), "$1,234.50"},
		{usd(-8.654), "-$8.65"},
		{usdSigned(71.82), "+$71.82"},
		{usdSigned(-0.03), "-$0.03"},
		{usd(1234567), "$1,234,567.00"},
		{num(28800), "28800"},
		{num(4.140632932473697), "4.1406"},
		{num(0.002288), "0.002288"},
		{val([]any{"aave_v3", "morpho"}), "[aave_v3, morpho]"},
		{interval(28800), "8h"},
		{interval(34482), "9h34m42s"},
		{sparkline([]float64{1, 2, 3}), "▁▅█"},
		{sparkline([]float64{5, 5}), "▄▄"},
		{truncate("abcdefghij", 6), "abc..."},
		{shortModel("claude-haiku-5-5"), "haiku"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
