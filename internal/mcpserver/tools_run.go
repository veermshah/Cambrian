package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---------- list_runs ----------

type ListRunsIn struct{}

type ListRunsOut struct {
	Source  string    `json:"source"`
	Default string    `json:"default"`
	Runs    []RunInfo `json:"runs"`
}

func (s *server) listRuns(ctx context.Context, _ *mcp.CallToolRequest, _ ListRunsIn) (*mcp.CallToolResult, ListRunsOut, error) {
	runs, err := s.src.ListRuns(ctx)
	if err != nil {
		return nil, ListRunsOut{}, err
	}
	out := ListRunsOut{Source: s.src.Describe(), Runs: runs}
	if def, err := pickRun(runs, s.defaultRun); err == nil {
		out.Default = def.ID
	}
	var w lineWriter
	w.f("%s from %s (newest first)", plural(len(runs), "run", "runs"), s.src.Describe())
	rows := make([][]string, 0, len(runs))
	for _, r := range runs {
		mark := " "
		if r.ID == out.Default {
			mark = "*"
		}
		rows = append(rows, []string{mark + " " + r.ID, day(r.CreatedAt), r.Mode, "brain=" + nonEmpty(r.Brain, "?"), r.Title})
	}
	w.raw(table([]string{"  run", "created", "mode", "brain", "title"}, rows))
	w.f("* default run (used when a tool gets no run argument)")
	return textResult(w.String()), out, nil
}

// ---------- run_summary ----------

type RunIn struct {
	Run string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
}

type GateCount struct {
	Gate     string `json:"gate"`
	Rejected int    `json:"rejected"`
}

type RunSummaryOut struct {
	Run            RunMeta        `json:"run"`
	Agents         int            `json:"agents"`
	ByStatus       map[string]int `json:"by_status"`
	Seeds          int            `json:"seeds"`
	Born           int            `json:"born"`
	NetPnLUSD      float64        `json:"net_pnl_usd"`
	BestAgentID    string         `json:"best_agent_id,omitempty"`
	Proposals      int            `json:"proposals"`
	Approved       int            `json:"approved"`
	RejectedByGate []GateCount    `json:"rejected_by_gate"`
	Regimes        []string       `json:"regimes"`
	Holdout        *HoldoutResult `json:"holdout,omitempty"`
}

// gateOrder is the order the orchestrator applies offspring gates
// (internal/sim/reproduce.go).
var gateOrder = []string{"novelty", "quality", "adversarial", "backtest", "significance"}

func (s *server) runSummary(ctx context.Context, _ *mcp.CallToolRequest, in RunIn) (*mcp.CallToolResult, RunSummaryOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, RunSummaryOut{}, err
	}
	b := v.b
	out := RunSummaryOut{Run: b.Run, Agents: len(b.Agents), ByStatus: map[string]int{}}
	origins := map[string]int{}
	for _, a := range b.Agents {
		out.ByStatus[a.Status]++
		out.NetPnLUSD += a.NetPnLUSD
		origins[a.Origin]++
		if a.Origin == "seed" {
			out.Seeds++
		} else {
			out.Born++
		}
	}
	best := v.bestAgent()
	if best != nil {
		out.BestAgentID = best.ID
	}
	rejected := map[string]int{}
	for _, p := range b.Proposals {
		out.Proposals++
		if p.Verdict == "approved" {
			out.Approved++
		} else if p.RejectedAt != nil {
			rejected[*p.RejectedAt]++
		}
	}
	for _, g := range gateOrder {
		out.RejectedByGate = append(out.RejectedByGate, GateCount{Gate: g, Rejected: rejected[g]})
		delete(rejected, g)
	}
	for _, g := range sortedKeys(rejected) {
		out.RejectedByGate = append(out.RejectedByGate, GateCount{Gate: g, Rejected: rejected[g]})
	}
	out.Regimes = regimeSpans(b.Epochs)
	if len(b.Holdout.Evolved)+len(b.Holdout.Seeds) > 0 {
		h := b.Holdout
		out.Holdout = &h
	}

	var w lineWriter
	w.f("%s  [%s]", nonEmpty(b.Run.Title, b.Run.ID), b.Run.ID)
	meta := []string{nonEmpty(b.Run.Mode, "run")}
	if b.Run.EpochCount > 0 {
		e := fmt.Sprintf("%d epochs", b.Run.EpochCount)
		if b.Run.EpochHours > 0 {
			e += fmt.Sprintf(" of %gh", b.Run.EpochHours)
		}
		meta = append(meta, e)
	}
	if b.Run.Brain != "" {
		brain := "brain " + b.Run.Brain
		if b.Run.OrchestratorModel != "" {
			brain += " (orchestrator " + b.Run.OrchestratorModel + ")"
		}
		meta = append(meta, brain)
	}
	if b.Run.ParentSelector != "" {
		meta = append(meta, "parent selector "+b.Run.ParentSelector)
	}
	if b.Run.Seed != 0 {
		meta = append(meta, fmt.Sprintf("seed %d", b.Run.Seed))
	}
	w.f("%s", strings.Join(meta, ", "))
	if b.Run.MarketSource != "" {
		w.f("Market: %s", truncate(b.Run.MarketSource, 200))
	}
	w.blank()

	statusParts := []string{}
	for _, st := range []string{"active", "paused", "dead"} {
		if n := out.ByStatus[st]; n > 0 {
			statusParts = append(statusParts, fmt.Sprintf("%d %s", n, st))
		}
	}
	for _, st := range sortedKeys(out.ByStatus) {
		if st != "active" && st != "paused" && st != "dead" {
			statusParts = append(statusParts, fmt.Sprintf("%d %s", out.ByStatus[st], st))
		}
	}
	w.f("Population   %d agents: %s", out.Agents, strings.Join(statusParts, ", "))
	w.f("             %d seeds, %d born (%d mutation, %d crossover)", out.Seeds, out.Born, origins["mutation"], origins["crossover"])
	capital := ""
	if b.Run.StartingCapitalUSD > 0 {
		capital = fmt.Sprintf(" (seeds start with %s each)", usd(b.Run.StartingCapitalUSD))
	}
	w.f("Net P&L      %s summed over all agents%s", usdSigned(out.NetPnLUSD), capital)
	if b.Run.LLMCalls > 0 {
		w.f("LLM spend    %s over %s calls", usd(b.Run.LLMSpendUSD), commas(fmt.Sprint(b.Run.LLMCalls)))
	} else if b.Run.LLMSpendUSD > 0 {
		w.f("LLM spend    %s", usd(b.Run.LLMSpendUSD))
	}
	if best != nil {
		w.f("Best agent   %s %s, gen %d, %s/%s/%s, %s", v.name(best.ID), usdSigned(best.NetPnLUSD), best.Generation, best.TaskType, best.Chain, shortModel(best.Model), best.Status)
	}
	if len(out.Regimes) > 0 {
		w.f("Regimes      %s", strings.Join(out.Regimes, ", "))
	}
	if n := len(b.Epochs); n > 0 {
		last := b.Epochs[n-1]
		line := fmt.Sprintf("Last epoch   e%d: %d alive, diversity %.2f", last.Epoch, last.Alive, last.Diversity)
		if last.NichesFilled > 0 {
			line += fmt.Sprintf(", %d niches filled", last.NichesFilled)
		}
		w.f("%s", line)
	}
	if out.Proposals > 0 {
		w.blank()
		w.f("Offspring gates: %d proposals, %d approved, %d rejected", out.Proposals, out.Approved, out.Proposals-out.Approved)
		parts := make([]string, 0, len(out.RejectedByGate))
		for _, g := range out.RejectedByGate {
			parts = append(parts, fmt.Sprintf("%s %d", g.Gate, g.Rejected))
		}
		w.f("  rejected at: %s", strings.Join(parts, ", "))
	}
	if out.Holdout != nil {
		h := out.Holdout
		w.blank()
		w.f("Holdout (sealed %s to %s, scored once at the end)", day(h.Start), day(h.End))
		w.f("  evolved mean %s, seeds mean %s, buy-and-hold %s", usdSigned(h.EvolvedMeanUSD), usdSigned(h.SeedsMeanUSD), usdSigned(h.BuyAndHoldUSD))
		if top := bestHoldout(h.Evolved); top != nil {
			w.f("  best evolved on holdout: %s %s over %s", v.name(top.AgentID), usdSigned(top.NetPnLUSD), plural(top.Trades, "trade", "trades"))
		}
		diff := h.EvolvedMeanUSD - h.SeedsMeanUSD
		switch {
		case diff > 0:
			w.f("  verdict: evolution beat the seeds by %s per agent on unseen data", usd(diff))
		case diff < 0:
			w.f("  verdict: evolved agents trailed the seeds by %s per agent on unseen data", usd(-diff))
		default:
			w.f("  verdict: evolved agents matched the seeds on unseen data")
		}
	}
	if len(b.Run.Notes) > 0 {
		w.blank()
		w.f("Notes")
		for _, n := range b.Run.Notes {
			w.f("- %s", n)
		}
	}
	return textResult(w.String()), out, nil
}

func bestHoldout(es []HoldoutEntry) *HoldoutEntry {
	var best *HoldoutEntry
	for i := range es {
		if best == nil || es[i].NetPnLUSD > best.NetPnLUSD {
			best = &es[i]
		}
	}
	return best
}

// regimeSpans compresses per-epoch regimes into "bull e3-9" spans.
func regimeSpans(epochs []EpochRecord) []string {
	var out []string
	for i := 0; i < len(epochs); {
		j := i
		for j+1 < len(epochs) && epochs[j+1].Regime == epochs[i].Regime {
			j++
		}
		if epochs[i].Regime != "" {
			if i == j {
				out = append(out, fmt.Sprintf("%s e%d", epochs[i].Regime, epochs[i].Epoch))
			} else {
				out = append(out, fmt.Sprintf("%s e%d-%d", epochs[i].Regime, epochs[i].Epoch, epochs[j].Epoch))
			}
		}
		i = j + 1
	}
	return out
}

// ---------- leaderboard ----------

type LeaderboardIn struct {
	Run    string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	Status string `json:"status,omitempty" jsonschema:"only agents with this status: active, paused or dead"`
	Task   string `json:"task,omitempty" jsonschema:"task type filter, substring match (momentum, liquidation_hunting, liquidity_provision, cross_chain_yield)"`
	Chain  string `json:"chain,omitempty" jsonschema:"chain filter, e.g. solana or base"`
	Model  string `json:"model,omitempty" jsonschema:"model filter, substring match, e.g. haiku or claude-opus-5-5"`
	Sort   string `json:"sort,omitempty" jsonschema:"net (default), gross, trades, win_rate, llm_cost, generation, birth, lifespan or name"`
	Asc    bool   `json:"asc,omitempty" jsonschema:"sort ascending instead of descending (name sorts ascending by default)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max rows, default 15, max 100"`
}

type LeaderRow struct {
	Rank       int     `json:"rank"`
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Generation int     `json:"generation"`
	TaskType   string  `json:"task_type"`
	Chain      string  `json:"chain"`
	Model      string  `json:"model"`
	NetPnLUSD  float64 `json:"net_pnl_usd"`
	Trades     int     `json:"trades"`
	WinRate    float64 `json:"win_rate"`
	BirthEpoch int     `json:"birth_epoch"`
	DeathEpoch *int    `json:"death_epoch,omitempty"`
}

type LeaderboardOut struct {
	Matched int         `json:"matched"`
	Rows    []LeaderRow `json:"rows"`
}

func (s *server) leaderboard(ctx context.Context, _ *mcp.CallToolRequest, in LeaderboardIn) (*mcp.CallToolResult, LeaderboardOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, LeaderboardOut{}, err
	}
	match := func(field, want string) bool {
		return want == "" || strings.Contains(strings.ToLower(field), strings.ToLower(strings.TrimSpace(want)))
	}
	var rows []*AgentRecord
	for _, a := range v.b.Agents {
		if in.Status != "" && !strings.EqualFold(a.Status, strings.TrimSpace(in.Status)) {
			continue
		}
		if !match(a.TaskType, in.Task) || !match(a.Chain, in.Chain) || !match(a.Model, in.Model) {
			continue
		}
		rows = append(rows, a)
	}
	key := strings.ToLower(strings.TrimSpace(in.Sort))
	if key == "" {
		key = "net"
	}
	metric := map[string]func(a *AgentRecord) float64{
		"net":        func(a *AgentRecord) float64 { return a.NetPnLUSD },
		"gross":      func(a *AgentRecord) float64 { return a.GrossPnLUSD },
		"trades":     func(a *AgentRecord) float64 { return float64(a.TradeCount) },
		"win_rate":   func(a *AgentRecord) float64 { return a.WinRate },
		"llm_cost":   func(a *AgentRecord) float64 { return a.LLMCostUSD },
		"generation": func(a *AgentRecord) float64 { return float64(a.Generation) },
		"birth":      func(a *AgentRecord) float64 { return float64(a.BirthEpoch) },
		"lifespan":   func(a *AgentRecord) float64 { return float64(lifespan(a, v.lastEpoch)) },
	}
	if key == "name" {
		// Names always read A to Z.
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	} else {
		f, ok := metric[key]
		if !ok {
			return nil, LeaderboardOut{}, fmt.Errorf("unknown sort %q; use net, gross, trades, win_rate, llm_cost, generation, birth, lifespan or name", in.Sort)
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if in.Asc {
				return f(rows[i]) < f(rows[j])
			}
			return f(rows[i]) > f(rows[j])
		})
	}
	limit := clampLimit(in.Limit, 15, 100)
	out := LeaderboardOut{Matched: len(rows)}
	var table2 [][]string
	for i, a := range rows {
		if i >= limit {
			break
		}
		out.Rows = append(out.Rows, LeaderRow{Rank: i + 1, ID: a.ID, Name: a.Name, Status: a.Status, Generation: a.Generation,
			TaskType: a.TaskType, Chain: a.Chain, Model: a.Model, NetPnLUSD: a.NetPnLUSD, Trades: a.TradeCount, WinRate: a.WinRate,
			BirthEpoch: a.BirthEpoch, DeathEpoch: a.DeathEpoch})
		status := a.Status
		if a.DeathEpoch != nil {
			status = fmt.Sprintf("dead e%d", *a.DeathEpoch)
		}
		table2 = append(table2, []string{fmt.Sprint(i + 1), a.Name, a.ID, status, fmt.Sprint(a.Generation),
			a.TaskType + "/" + a.Chain + "/" + shortModel(a.Model), usdSigned(a.NetPnLUSD), fmt.Sprint(a.TradeCount), pct(a.WinRate)})
	}
	var w lineWriter
	filters := []string{}
	for _, f := range [][2]string{{"status", in.Status}, {"task", in.Task}, {"chain", in.Chain}, {"model", in.Model}} {
		if f[1] != "" {
			filters = append(filters, f[0]+"="+f[1])
		}
	}
	dir := "desc"
	if in.Asc || key == "name" {
		dir = "asc"
	}
	head := fmt.Sprintf("Leaderboard for %s: %d of %d agents", v.b.Run.ID, len(out.Rows), len(rows))
	if len(filters) > 0 {
		head += " matching " + strings.Join(filters, ", ")
	}
	w.f("%s, by %s (%s)", head, key, dir)
	if len(rows) == 0 {
		w.f("No agents match. Statuses in this run: %s", strings.Join(v.statuses(), ", "))
		return textResult(w.String()), out, nil
	}
	w.raw(table([]string{"#", "agent", "id", "status", "gen", "task/chain/model", "net", "trades", "win"}, table2))
	return textResult(w.String()), out, nil
}

func (v *runView) statuses() []string {
	seen := map[string]bool{}
	for _, a := range v.b.Agents {
		seen[a.Status] = true
	}
	return sortedKeys(seen)
}

func lifespan(a *AgentRecord, lastEpoch int) int {
	end := lastEpoch
	if a.DeathEpoch != nil {
		end = *a.DeathEpoch
	}
	return end - a.BirthEpoch + 1
}

func clampLimit(n, def, maxN int) int {
	if n <= 0 {
		return def
	}
	return min(n, maxN)
}

// ---------- recent_events ----------

type EventsIn struct {
	Run        string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	Epoch      int    `json:"epoch,omitempty" jsonschema:"only this epoch; use -1 for the last epoch"`
	SinceEpoch int    `json:"since_epoch,omitempty" jsonschema:"only this epoch and later"`
	Type       string `json:"type,omitempty" jsonschema:"birth, death, pause, resume, proposal_rejected, milestone, or decision for strategist config changes"`
	Agent      string `json:"agent,omitempty" jsonschema:"only events about this agent (name or id)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"max events (or agents for type=decision), default 25, max 200"`
}

type AgentChanges struct {
	AgentID    string         `json:"agent_id"`
	Name       string         `json:"name"`
	Decisions  int            `json:"decisions"`
	Defensive  int            `json:"defensive"`
	Changes    map[string]any `json:"changes"`
	LastReason string         `json:"last_reasoning"`
	CostUSD    float64        `json:"cost_usd"`
	FirstEpoch int            `json:"first_epoch"`
	LastEpoch  int            `json:"last_epoch"`
}

type EventsOut struct {
	FromEpoch  int            `json:"from_epoch"`
	ToEpoch    int            `json:"to_epoch"`
	Matched    int            `json:"matched"`
	Events     []RunEvent     `json:"events,omitempty"`
	Strategist []AgentChanges `json:"strategist,omitempty"`
}

func (s *server) recentEvents(ctx context.Context, _ *mcp.CallToolRequest, in EventsIn) (*mcp.CallToolResult, EventsOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, EventsOut{}, err
	}
	var agent *AgentRecord
	if strings.TrimSpace(in.Agent) != "" {
		if agent, err = v.resolve(in.Agent); err != nil {
			return nil, EventsOut{}, err
		}
	}
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	from, to := 0, 1<<30
	switch {
	case in.Epoch == -1:
		from, to = v.lastEpoch, v.lastEpoch
	case in.Epoch > 0:
		from, to = in.Epoch, in.Epoch
	case in.SinceEpoch > 0:
		from = in.SinceEpoch
	case typ == "decision" && agent == nil:
		from, to = v.lastEpoch, v.lastEpoch // a whole run of decisions is too much
	}
	if typ == "decision" || typ == "decisions" {
		return s.strategistChanges(v, agent, from, to, clampLimit(in.Limit, 25, 200))
	}

	limit := clampLimit(in.Limit, 25, 200)
	var hits []RunEvent
	counts := map[string]int{}
	for _, e := range v.b.Events {
		if e.Epoch < from || e.Epoch > to {
			continue
		}
		if agent != nil && (e.AgentID == nil || *e.AgentID != agent.ID) {
			continue
		}
		counts[e.Type]++
		if typ != "" && e.Type != typ {
			continue
		}
		hits = append(hits, e)
	}
	if typ != "" && len(hits) == 0 && counts[typ] == 0 && !knownEventType(v, typ) {
		return nil, EventsOut{}, fmt.Errorf("unknown event type %q; this run has: %s, decision", in.Type, strings.Join(eventTypes(v), ", "))
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].At > hits[j].At })
	out := EventsOut{FromEpoch: max(from, 1), ToEpoch: min(to, v.lastEpoch), Matched: len(hits)}
	if len(hits) > limit {
		out.Events = hits[:limit]
	} else {
		out.Events = hits
	}

	var w lineWriter
	scope := describeScope(from, to, v.lastEpoch)
	what := "events"
	if typ != "" {
		what = typ + " events"
	}
	if agent != nil {
		what += " for " + v.name(agent.ID)
	}
	w.f("%d %s %s, showing %d newest", len(hits), what, scope, len(out.Events))
	rows := make([][]string, 0, len(out.Events))
	for _, e := range out.Events {
		rows = append(rows, []string{fmt.Sprintf("e%d", e.Epoch), clock(e.At), e.Type, truncate(e.Text, 160)})
	}
	if len(rows) > 0 {
		w.raw(table([]string{"epoch", "time", "type", "what happened"}, rows))
	}
	if typ == "" && len(counts) > 0 {
		parts := []string{}
		for _, k := range sortedKeys(counts) {
			parts = append(parts, fmt.Sprintf("%s %d", k, counts[k]))
		}
		w.f("By type: %s", strings.Join(parts, ", "))
	}
	nd := 0
	for _, d := range v.b.Decisions {
		if d.Epoch >= from && d.Epoch <= to && (agent == nil || d.AgentID == agent.ID) {
			nd++
		}
	}
	if nd > 0 {
		w.f("Plus %s in this range (type=decision shows what changed).", plural(nd, "strategist decision", "strategist decisions"))
	}
	return textResult(w.String()), out, nil
}

func knownEventType(v *runView, typ string) bool {
	for _, t := range eventTypes(v) {
		if t == typ {
			return true
		}
	}
	return false
}

func eventTypes(v *runView) []string {
	seen := map[string]bool{}
	for _, e := range v.b.Events {
		seen[e.Type] = true
	}
	return sortedKeys(seen)
}

func describeScope(from, to, last int) string {
	switch {
	case from <= 1 && to >= last:
		return "across the run"
	case from == to:
		return fmt.Sprintf("in epoch %d", from)
	case to >= last:
		return fmt.Sprintf("since epoch %d", from)
	default:
		return fmt.Sprintf("in epochs %d to %d", from, to)
	}
}

// strategistChanges groups strategist decisions by agent and shows each
// config key's path through the range (previous value -> new value).
func (s *server) strategistChanges(v *runView, agent *AgentRecord, from, to, limit int) (*mcp.CallToolResult, EventsOut, error) {
	out := EventsOut{FromEpoch: max(from, 1), ToEpoch: min(to, v.lastEpoch)}
	type acc struct {
		AgentChanges
		trail map[string][]any
		prev  map[string]any
	}
	byAgent := map[string]*acc{}
	var order []string
	prevVal := map[string]map[string]any{} // agent -> key -> last value seen before the range
	for _, d := range v.b.Decisions {
		if agent != nil && d.AgentID != agent.ID {
			continue
		}
		if d.Epoch < from {
			if prevVal[d.AgentID] == nil {
				prevVal[d.AgentID] = map[string]any{}
			}
			for k, x := range d.ConfigChanges {
				prevVal[d.AgentID][k] = x
			}
			continue
		}
		if d.Epoch > to {
			continue
		}
		a := byAgent[d.AgentID]
		if a == nil {
			a = &acc{AgentChanges: AgentChanges{AgentID: d.AgentID, Name: v.shortName(d.AgentID), Changes: map[string]any{}, FirstEpoch: d.Epoch}, trail: map[string][]any{}}
			byAgent[d.AgentID] = a
			order = append(order, d.AgentID)
		}
		a.Decisions++
		if d.ActionSignal == "defensive" {
			a.Defensive++
		}
		a.CostUSD += d.CostUSD
		a.LastEpoch = d.Epoch
		a.LastReason = d.Reasoning
		for _, k := range sortedKeys(d.ConfigChanges) {
			a.trail[k] = append(a.trail[k], d.ConfigChanges[k])
			a.Changes[k] = d.ConfigChanges[k]
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		ai, aj := byAgent[order[i]], byAgent[order[j]]
		if ai.Decisions != aj.Decisions {
			return ai.Decisions > aj.Decisions
		}
		return order[i] < order[j]
	})
	total := 0
	for _, id := range order {
		total += byAgent[id].Decisions
	}
	out.Matched = total

	var w lineWriter
	who := fmt.Sprintf("%s by %s", plural(total, "strategist decision", "strategist decisions"), plural(len(order), "agent", "agents"))
	if agent != nil {
		who = fmt.Sprintf("%s by %s", plural(total, "strategist decision", "strategist decisions"), v.name(agent.ID))
	}
	w.f("%s %s", who, describeScope(from, to, v.lastEpoch))
	if total == 0 {
		w.f("No strategist decisions recorded here.")
		if len(v.b.Decisions) == 0 {
			w.f("This source does not include strategist decisions.")
		}
		return textResult(w.String()), out, nil
	}
	shown := 0
	for _, id := range order {
		if shown >= limit {
			w.f("... %d more agents (raise limit to see them)", len(order)-shown)
			break
		}
		shown++
		a := byAgent[id]
		out.Strategist = append(out.Strategist, a.AgentChanges)
		sig := ""
		if a.Defensive > 0 {
			sig = fmt.Sprintf(", %d defensive", a.Defensive)
		}
		w.f("%s (%s): %s%s", a.Name, id, plural(a.Decisions, "decision", "decisions"), sig)
		for _, k := range sortedKeys(a.trail) {
			steps := []string{}
			if p, ok := prevVal[id][k]; ok {
				steps = append(steps, val(p))
			}
			for _, x := range a.trail[k] {
				steps = append(steps, val(x))
			}
			if len(steps) > 5 {
				steps = append(steps[:2], append([]string{"..."}, steps[len(steps)-2:]...)...)
			}
			w.f("  %s: %s", k, strings.Join(steps, " -> "))
		}
		if a.LastReason != "" {
			w.f("  why (latest): %s", truncate(a.LastReason, 180))
		}
	}
	return textResult(w.String()), out, nil
}
