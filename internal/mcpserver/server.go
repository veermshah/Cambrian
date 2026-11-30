// Package mcpserver exposes Cambrian's swarm history as a Model Context
// Protocol server, so Claude (Desktop or Code) can answer questions like
// "why did Pikaia serena die?" or "show the lineage of the best agent".
//
// Data comes from a Source: recorded run bundles written by cmd/sim (the
// default, fully offline) or the live swarm's read-only REST API. Every
// tool is read-only and returns compact, human-readable text plus the
// same answer as structured content.
package mcpserver

import (
	"context"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options configures New.
type Options struct {
	// Version is reported to clients in the initialize handshake.
	Version string
	// Logger receives SDK activity logs. Nil disables logging.
	Logger *slog.Logger
	// DefaultRun is the run tools read when the caller passes none.
	// Empty means the newest run the source lists.
	DefaultRun string
}

const instructions = `Cambrian is a self-evolving swarm of DeFi trading agents. Agents carry a genome (strategist prompt, strategy config, bandit policies, learned rules), trade for epochs, breed through mutation or crossover, and die with a postmortem and lessons. Every offspring proposal passes gates in order: novelty, LLM quality check, bull/bear adversarial review, backtest, significance.

Agents are named like "Pikaia serena" and have ids like ag-006; any agent argument accepts either (case-insensitive, typos tolerated) or "best" for the top agent by net P&L. Tools read the newest run unless you pass run (see list_runs). Start with run_summary for the big picture.`

// server holds the source; tools build a fresh runView per call.
type server struct {
	src        Source
	defaultRun string
}

// New builds the MCP server with all Cambrian tools registered.
func New(src Source, opts *Options) *mcp.Server {
	if opts == nil {
		opts = &Options{}
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "cambrian", Title: "Cambrian swarm", Version: version}, &mcp.ServerOptions{
		Instructions: instructions,
		Logger:       opts.Logger,
	})
	s := &server{src: src, defaultRun: opts.DefaultRun}
	s.register(srv)
	return srv
}

// view loads a run and indexes it.
func (s *server) view(ctx context.Context, run string) (*runView, error) {
	if strings.TrimSpace(run) == "" {
		run = s.defaultRun
	}
	b, err := s.src.Load(ctx, run)
	if err != nil {
		return nil, err
	}
	return newRunView(b), nil
}

// readOnly marks a tool as a pure read for clients that show hints.
func readOnly(title string) *mcp.ToolAnnotations {
	f := false
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &f}
}

// textResult wraps rendered text; the typed output becomes structured
// content automatically.
func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func (s *server) register(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_runs",
		Description: "List the recorded runs this server can read, newest first, with the default run marked. Pass a run id to any other tool to read that run instead of the newest.",
		Annotations: readOnly("List runs"),
	}, s.listRuns)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "run_summary",
		Description: "Headline stats for a run: population (alive, paused, dead, born), net P&L, LLM spend, best agent, regimes, the offspring gate funnel, and the sealed holdout result (evolved vs seeds vs buy-and-hold). Start here.",
		Annotations: readOnly("Run summary"),
	}, s.runSummary)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "leaderboard",
		Description: "Rank agents by net P&L or another metric. Filter by status (active, paused, dead), task, chain or model (substrings work, e.g. model=haiku). Use it to find agents worth asking about.",
		Annotations: readOnly("Leaderboard"),
	}, s.leaderboard)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_agent",
		Description: "Full profile of one agent: niche, P&L breakdown, equity sparkline, family, genome (prompt, config, policies, learned rules) and its latest strategist decisions.",
		Annotations: readOnly("Agent profile"),
	}, s.getAgent)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "why_did_it_die",
		Description: "Explain an agent's death: cause, final P&L and what ate it, the losing streak in its equity, regime at death, obituary, lessons the swarm recorded, and its last strategist decisions. For a living agent it says so and lists who did die.",
		Annotations: readOnly("Why did it die"),
	}, s.whyDidItDie)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "lineage",
		Description: "Family tree of an agent: ancestors up to the seeds (including crossover second parents) and all descendants, as indented trees with status and net P&L.",
		Annotations: readOnly("Lineage"),
	}, s.lineage)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "proposal_trail",
		Description: "Gate-by-gate verdicts for an offspring proposal (novelty, quality, adversarial review, backtest, significance), by proposal id or by agent. For an agent it shows the proposal that created it plus the proposals it parented.",
		Annotations: readOnly("Proposal trail"),
	}, s.proposalTrail)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "compare_agents",
		Description: "Compare two agents: how they are related, performance side by side, and a key-by-key genome diff (model, task, chain, prompt, strategy config, policies, rules).",
		Annotations: readOnly("Compare agents"),
	}, s.compareAgents)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "recent_events",
		Description: "Timeline of births, deaths, pauses, resumes, rejected proposals and milestones, filtered by epoch, type or agent, newest first. Use type=decision to see what the strategists changed (grouped by agent, defaults to the last epoch).",
		Annotations: readOnly("Recent events"),
	}, s.recentEvents)
}
