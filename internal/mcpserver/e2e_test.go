package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect wires a client to New(src) over the SDK's in-memory transport.
func connect(t *testing.T, src Source, opts *Options) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := New(src, opts).Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callText(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, *mcp.CallToolResult) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res
}

func TestEndToEndInMemory(t *testing.T) {
	cs := connect(t, simSource(t), &Options{Version: "test"})
	ctx := context.Background()

	init := cs.InitializeResult()
	if init == nil || init.ServerInfo.Name != "cambrian" || !strings.Contains(init.Instructions, "Pikaia serena") {
		t.Fatalf("unexpected initialize result: %+v", init)
	}

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"list_runs", "run_summary", "leaderboard", "get_agent", "why_did_it_die", "lineage", "proposal_trail", "compare_agents", "recent_events"}
	got := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		got[tool.Name] = tool
	}
	if len(got) != len(want) {
		t.Errorf("got %d tools, want %d", len(got), len(want))
	}
	for _, name := range want {
		tool := got[name]
		if tool == nil {
			t.Errorf("missing tool %s", name)
			continue
		}
		if tool.Description == "" || strings.ContainsAny(tool.Description, "\u2014\u2013") {
			t.Errorf("%s: description empty or contains a dash character: %q", name, tool.Description)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: should be annotated read-only", name)
		}
		if tool.OutputSchema == nil {
			t.Errorf("%s: missing output schema", name)
		}
		raw, _ := json.Marshal(tool.InputSchema)
		if strings.ContainsAny(string(raw), "\u2014\u2013") {
			t.Errorf("%s: input schema contains a dash character", name)
		}
	}

	calls := []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"list_runs", nil, []string{"sim-7-offline", "sample", "* sim-7-offline"}},
		{"run_summary", map[string]any{}, []string{"22 agents", "Holdout", "novelty 26"}},
		{"leaderboard", map[string]any{"status": "dead"}, []string{"4 of 4 agents", "Hallucigenia major"}},
		{"get_agent", map[string]any{"agent": "pikaia serena"}, []string{"Pikaia serena (ag-006)", "Genome"}},
		{"why_did_it_die", map[string]any{"agent": "Hallucigenia major"}, []string{"died in epoch 19", "Obituary"}},
		{"lineage", map[string]any{"agent": "best"}, []string{"Marrella socialis (ag-009)", "Marrella magna"}},
		{"proposal_trail", map[string]any{"agent": "ag-009"}, []string{"prop-ag-005-640151f2", "backtest"}},
		{"compare_agents", map[string]any{"a": "Pikaia serena", "b": "Pikaia regalis"}, []string{"child of Pikaia serena", "min_profit_usd"}},
		{"recent_events", map[string]any{"type": "decision"}, []string{"strategist decisions", "epoch 30"}},
	}
	for _, c := range calls {
		text, res := callText(t, cs, c.tool, c.args)
		if res.IsError {
			t.Errorf("%s: tool error: %s", c.tool, text)
			continue
		}
		if res.StructuredContent == nil {
			t.Errorf("%s: no structured content", c.tool)
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: output missing %q\n%s", c.tool, w, text)
			}
		}
		if strings.ContainsAny(text, "\u2014") {
			t.Errorf("%s: output contains an em dash", c.tool)
		}
		if testing.Verbose() {
			t.Logf("=== %s %v\n%s", c.tool, c.args, text)
		}
	}

	// Tool errors come back as IsError results the model can read and
	// recover from, not protocol failures.
	text, res := callText(t, cs, "get_agent", map[string]any{"agent": "pikaia"})
	if !res.IsError || !strings.Contains(text, "matches 4 agents") {
		t.Errorf("ambiguous name: want IsError with candidates, got %v %q", res.IsError, text)
	}
	text, res = callText(t, cs, "run_summary", map[string]any{"run": "nope"})
	if !res.IsError || !strings.Contains(text, "available runs") {
		t.Errorf("unknown run: want IsError listing runs, got %v %q", res.IsError, text)
	}
	// Missing required argument is rejected by schema validation.
	if _, res = callText(t, cs, "get_agent", map[string]any{}); !res.IsError {
		t.Errorf("missing agent argument should be a tool error")
	}
}

func TestDefaultRunOption(t *testing.T) {
	cs := connect(t, simSource(t), &Options{DefaultRun: "sample"})
	text, _ := callText(t, cs, "list_runs", nil)
	if !strings.Contains(text, "* sample") {
		t.Errorf("default run not marked:\n%s", text)
	}
	text, res := callText(t, cs, "run_summary", nil)
	if res.IsError || !strings.Contains(text, "[sample]") {
		t.Errorf("run_summary should read the default run, got:\n%s", text)
	}
}
