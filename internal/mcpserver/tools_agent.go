package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---------- get_agent ----------

type AgentIn struct {
	Run       string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	Agent     string `json:"agent" jsonschema:"agent name (e.g. Pikaia serena), id (e.g. ag-006) or best"`
	Decisions int    `json:"decisions,omitempty" jsonschema:"how many recent strategist decisions to include, default 5, max 50"`
}

type AgentOut struct {
	Agent           *AgentRecord     `json:"agent"`
	RecentDecisions []DecisionRecord `json:"recent_decisions"`
	TotalDecisions  int              `json:"total_decisions"`
}

func (s *server) getAgent(ctx context.Context, _ *mcp.CallToolRequest, in AgentIn) (*mcp.CallToolResult, AgentOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, AgentOut{}, err
	}
	a, err := v.resolve(in.Agent)
	if err != nil {
		return nil, AgentOut{}, err
	}
	ds := v.decisions[a.ID]
	n := clampLimit(in.Decisions, 5, 50)
	recent := ds[max(0, len(ds)-n):]
	out := AgentOut{Agent: a, RecentDecisions: recent, TotalDecisions: len(ds)}

	var w lineWriter
	w.f("%s (%s), %s", a.Name, a.ID, statusWithDeath(a))
	w.f("%s, generation %d, %s", originPhrase(v, a), a.Generation, lifePhrase(a, v.lastEpoch))
	w.f("Niche      %s on %s with %s", a.TaskType, a.Chain, a.Model)
	w.f("P&L        %s", pnlPhrase(a))
	if a.TradeCount > 0 || a.WinRate > 0 {
		w.f("Trading    %s, win rate %s", plural(a.TradeCount, "trade", "trades"), pct(a.WinRate))
	}
	if len(a.Equity) > 0 {
		w.f("Equity     %s", equityLine(a.Equity))
	}
	w.f("Family     %s", familyPhrase(v, a))
	if a.CladeWins+a.CladeLosses > 0 {
		w.f("           clade record %d winning, %d losing epochs", a.CladeWins, a.CladeLosses)
	}
	if a.MutationSummary != nil {
		w.f("Mutation   %s", truncate(*a.MutationSummary, 300))
	}
	if act := activityPhrase(v, a); act != "" {
		w.f("Activity   %s", act)
	}
	w.blank()
	writeGenome(&w, a.Genome)
	if len(ds) > 0 {
		w.blank()
		w.f("Latest strategist decisions (%d of %d)", len(recent), len(ds))
		writeDecisions(&w, recent)
	}
	return textResult(w.String()), out, nil
}

func statusWithDeath(a *AgentRecord) string {
	if a.DeathEpoch != nil {
		return fmt.Sprintf("dead since epoch %d", *a.DeathEpoch)
	}
	return a.Status
}

func originPhrase(v *runView, a *AgentRecord) string {
	switch {
	case a.Origin == "seed" || a.ParentID == nil:
		return "Seed"
	case a.SecondParentID != nil:
		return fmt.Sprintf("Crossover of %s and %s", v.name(*a.ParentID), v.name(*a.SecondParentID))
	default:
		return fmt.Sprintf("%s of %s", strings.ToUpper(a.Origin[:1])+a.Origin[1:], v.name(*a.ParentID))
	}
}

func lifePhrase(a *AgentRecord, last int) string {
	if a.DeathEpoch != nil {
		return fmt.Sprintf("born e%d, died e%d (%d epochs)", a.BirthEpoch, *a.DeathEpoch, lifespan(a, last))
	}
	return fmt.Sprintf("born e%d, alive through e%d (%d epochs)", a.BirthEpoch, last, lifespan(a, last))
}

func pnlPhrase(a *AgentRecord) string {
	if a.GrossPnLUSD == 0 && a.InfraCostUSD == 0 {
		// Live API rows carry net P&L only (plus LLM spend for the dead).
		s := fmt.Sprintf("net %s on %s capital", usdSigned(a.NetPnLUSD), usd(a.CapitalUSD))
		if a.LLMCostUSD > 0 {
			s += fmt.Sprintf(", LLM spend %s", usd(a.LLMCostUSD))
		}
		return s
	}
	return fmt.Sprintf("net %s = gross %s - LLM %s - infra %s, on %s capital",
		usdSigned(a.NetPnLUSD), usdSigned(a.GrossPnLUSD), usd(a.LLMCostUSD), usd(a.InfraCostUSD), usd(a.CapitalUSD))
}

func familyPhrase(v *runView, a *AgentRecord) string {
	parts := []string{}
	if a.ParentID != nil {
		p := "parent " + v.name(*a.ParentID)
		if a.SecondParentID != nil {
			p += ", second parent " + v.name(*a.SecondParentID)
		}
		parts = append(parts, p)
	}
	kids := v.children[a.ID]
	if len(kids) == 0 {
		parts = append(parts, "no children")
	} else {
		names := make([]string, len(kids))
		for i, k := range kids {
			names[i] = fmt.Sprintf("%s (%s)", v.shortName(k), statusOf(v, k))
		}
		parts = append(parts, plural(len(kids), "child", "children")+": "+strings.Join(names, ", "))
	}
	return strings.Join(parts, "; ")
}

func statusOf(v *runView, id string) string {
	if a := v.byID[id]; a != nil {
		if a.DeathEpoch != nil {
			return fmt.Sprintf("dead e%d", *a.DeathEpoch)
		}
		return a.Status
	}
	return "unknown"
}

func activityPhrase(v *runView, a *AgentRecord) string {
	evs := v.events[a.ID]
	counts := map[string]int{}
	for _, e := range evs {
		counts[e.Type]++
	}
	parts := []string{}
	for _, t := range [][3]string{{"pause", "pause", "pauses"}, {"resume", "resume", "resumes"},
		{"proposal_rejected", "rejected offspring proposal", "rejected offspring proposals"}} {
		if n := counts[t[0]]; n > 0 {
			parts = append(parts, plural(n, t[1], t[2]))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	s := strings.Join(parts, ", ")
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type == "pause" || evs[i].Type == "resume" {
			s += fmt.Sprintf("; last e%d: %s", evs[i].Epoch, truncate(evs[i].Text, 100))
			break
		}
	}
	return s
}

func writeGenome(w *lineWriter, g GenomeView) {
	w.f("Genome")
	if g.StrategistPrompt != "" {
		w.f("  prompt     %q", truncate(g.StrategistPrompt, 400))
	}
	if g.StrategistIntervalSeconds > 0 {
		w.f("  cadence    strategist runs every %s", interval(g.StrategistIntervalSeconds))
	}
	if len(g.BanditPolicies) > 0 {
		w.f("  policies   %s", strings.Join(g.BanditPolicies, ", "))
	}
	if len(g.StrategyConfig) > 0 {
		keys := sortedKeys(g.StrategyConfig)
		w.f("  config     (as of its last epoch; strategists keep tuning it)")
		w.f("             %s = %s", keys[0], val(g.StrategyConfig[keys[0]]))
		for _, k := range keys[1:] {
			w.f("             %s = %s", k, val(g.StrategyConfig[k]))
		}
	}
	if len(g.LearnedRules) == 0 {
		w.f("  rules      none learned")
	} else {
		for i, r := range g.LearnedRules {
			label := "           "
			if i == 0 {
				label = "  rules    "
			}
			conf := ""
			if r.Confidence > 0 {
				conf = fmt.Sprintf(" (confidence %.2f)", r.Confidence)
			}
			w.f("%s %s%s", label, truncate(r.Text, 200), conf)
		}
	}
}

func interval(sec int) string {
	return strings.TrimSuffix(strings.TrimSuffix((time.Duration(sec)*time.Second).String(), "0s"), "0m")
}

func writeDecisions(w *lineWriter, ds []DecisionRecord) {
	for _, d := range ds {
		ch := []string{}
		for _, k := range sortedKeys(d.ConfigChanges) {
			ch = append(ch, k+"="+val(d.ConfigChanges[k]))
		}
		change := "no config change"
		if len(ch) > 0 {
			change = strings.Join(ch, ", ")
		}
		w.f("  e%d %s  %s  %s", d.Epoch, clock(d.At), nonEmpty(d.ActionSignal, "?"), change)
		if d.Reasoning != "" {
			w.f("      %s", truncate(d.Reasoning, 180))
		}
	}
}

// ---------- why_did_it_die ----------

type DeathOut struct {
	AgentID       string           `json:"agent_id"`
	Name          string           `json:"name"`
	Status        string           `json:"status"`
	Dead          bool             `json:"dead"`
	Cause         string           `json:"cause,omitempty"`
	BirthEpoch    int              `json:"birth_epoch"`
	DeathEpoch    *int             `json:"death_epoch,omitempty"`
	NetPnLUSD     float64          `json:"net_pnl_usd"`
	GrossPnLUSD   float64          `json:"gross_pnl_usd"`
	LLMCostUSD    float64          `json:"llm_cost_usd"`
	InfraCostUSD  float64          `json:"infra_cost_usd"`
	LosingStreak  int              `json:"losing_streak_epochs"`
	RegimeAtDeath string           `json:"regime_at_death,omitempty"`
	Obituary      string           `json:"obituary,omitempty"`
	Lessons       []Lesson         `json:"lessons"`
	LastDecisions []DecisionRecord `json:"last_decisions"`
	EquityTail    []EquityPoint    `json:"equity_tail"`
	DeadInRun     []string         `json:"dead_in_run,omitempty"`
}

func (s *server) whyDidItDie(ctx context.Context, _ *mcp.CallToolRequest, in AgentIn) (*mcp.CallToolResult, DeathOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, DeathOut{}, err
	}
	a, err := v.resolve(in.Agent)
	if err != nil {
		return nil, DeathOut{}, err
	}
	out := DeathOut{AgentID: a.ID, Name: a.Name, Status: a.Status, Dead: a.Status == "dead" || a.DeathEpoch != nil,
		Cause: deref(a.CauseOfDeath), BirthEpoch: a.BirthEpoch, DeathEpoch: a.DeathEpoch, NetPnLUSD: a.NetPnLUSD,
		GrossPnLUSD: a.GrossPnLUSD, LLMCostUSD: a.LLMCostUSD, InfraCostUSD: a.InfraCostUSD, Obituary: deref(a.Obituary),
		Lessons: v.lessons[a.ID]}
	var w lineWriter

	if !out.Dead {
		for _, d := range v.b.Agents {
			if d.Status == "dead" || d.DeathEpoch != nil {
				out.DeadInRun = append(out.DeadInRun, d.ID)
			}
		}
		w.f("%s (%s) is not dead: it is %s with net %s after %s (born e%d).", a.Name, a.ID, a.Status, usdSigned(a.NetPnLUSD),
			plural(lifespan(a, v.lastEpoch), "epoch", "epochs"), a.BirthEpoch)
		if act := activityPhrase(v, a); act != "" {
			w.f("Activity: %s", act)
		}
		if len(out.DeadInRun) == 0 {
			w.f("No agent has died in run %s.", v.b.Run.ID)
		} else {
			w.f("Agents that did die in run %s:", v.b.Run.ID)
			for _, id := range out.DeadInRun {
				d := v.byID[id]
				when := ""
				if d.DeathEpoch != nil {
					when = fmt.Sprintf("e%d, ", *d.DeathEpoch)
				}
				w.f("  %s: %s%s, net %s", v.name(id), when, nonEmpty(humanize(deref(d.CauseOfDeath)), "cause not recorded"), usdSigned(d.NetPnLUSD))
			}
		}
		return textResult(w.String()), out, nil
	}

	head := fmt.Sprintf("%s (%s) died", a.Name, a.ID)
	if a.DeathEpoch != nil {
		head += fmt.Sprintf(" in epoch %d", *a.DeathEpoch)
		if e := v.epoch(*a.DeathEpoch); e != nil && e.Regime != "" {
			out.RegimeAtDeath = e.Regime
			head += fmt.Sprintf(" (%s market)", e.Regime)
		}
	}
	if out.Cause != "" {
		head += ": " + humanize(out.Cause)
	}
	w.f("%s", head)
	w.f("Lived      %s as a gen %d %s agent on %s (%s)", lifePhrase(a, v.lastEpoch), a.Generation, a.TaskType, a.Chain, shortModel(a.Model))
	w.f("Final      %s, %s, win rate %s", pnlPhrase(a), plural(a.TradeCount, "trade", "trades"), pct(a.WinRate))

	// What ate the money.
	costs := a.LLMCostUSD + a.InfraCostUSD
	switch {
	case a.GrossPnLUSD > 0 && a.NetPnLUSD < 0:
		w.f("Diagnosis  its trades made money (gross %s) but costs of %s (infra %s, LLM %s) pushed it under water",
			usdSigned(a.GrossPnLUSD), usd(costs), usd(a.InfraCostUSD), usd(a.LLMCostUSD))
	case a.GrossPnLUSD < 0:
		w.f("Diagnosis  its trades lost money outright (gross %s); costs added %s", usdSigned(a.GrossPnLUSD), usd(costs))
	case a.GrossPnLUSD > 0 && a.NetPnLUSD >= 0:
		w.f("Diagnosis  still net positive overall (%s), so the kill rule fired on its recent epochs, not its lifetime total", usdSigned(a.NetPnLUSD))
	}

	if len(a.Equity) > 0 {
		tail := a.Equity[max(0, len(a.Equity)-10):]
		out.EquityTail = tail
		out.LosingStreak = losingStreak(a.Equity)
		w.f("Equity     last %d epochs %s", len(tail), equityLine(tail))
		peak := a.Equity[0]
		for _, p := range a.Equity {
			if p.EquityUSD > peak.EquityUSD {
				peak = p
			}
		}
		last := a.Equity[len(a.Equity)-1]
		if out.LosingStreak > 0 {
			first := last.Epoch - out.LosingStreak + 1
			line := fmt.Sprintf("lost money in each of its last %s (e%d to e%d)", plural(out.LosingStreak, "epoch", "epochs"), first, last.Epoch)
			if rs := regimesBetween(v, first, last.Epoch); rs != "" {
				line += " while the market was " + rs
			}
			w.f("Streak     %s", line)
		}
		if peak.Epoch != last.Epoch {
			w.f("Peak       %s at e%d, %s below that at death", usd(peak.EquityUSD), peak.Epoch, usd(peak.EquityUSD-last.EquityUSD))
		}
	}
	if out.Obituary != "" {
		w.blank()
		w.f("Obituary: %s", out.Obituary)
	}
	w.blank()
	if len(out.Lessons) == 0 {
		w.f("Lessons: none recorded for this agent.")
	} else {
		w.f("Lessons the swarm recorded")
		for _, l := range out.Lessons {
			w.f("  [%s, e%d] %s", humanize(l.Category), l.Epoch, l.Text)
		}
	}
	ds := v.decisions[a.ID]
	out.LastDecisions = ds[max(0, len(ds)-clampLimit(in.Decisions, 5, 50)):]
	if len(out.LastDecisions) > 0 {
		w.blank()
		w.f("Last strategist decisions (%d of %d)", len(out.LastDecisions), len(ds))
		writeDecisions(&w, out.LastDecisions)
	}
	if kids := v.children[a.ID]; len(kids) > 0 {
		w.blank()
		w.f("Legacy: %s survive in its line (see lineage).", plural(countAlive(v, kids), "direct child", "direct children"))
	}
	return textResult(w.String()), out, nil
}

// losingStreak counts trailing epochs whose equity fell.
func losingStreak(eq []EquityPoint) int {
	n := 0
	for i := len(eq) - 1; i > 0; i-- {
		if eq[i].EquityUSD < eq[i-1].EquityUSD {
			n++
		} else {
			break
		}
	}
	return n
}

func regimesBetween(v *runView, from, to int) string {
	var seen []string
	for e := from; e <= to; e++ {
		if r := v.epoch(e); r != nil && r.Regime != "" && (len(seen) == 0 || seen[len(seen)-1] != r.Regime) {
			seen = append(seen, r.Regime)
		}
	}
	return strings.Join(seen, " then ")
}

func countAlive(v *runView, ids []string) int {
	n := 0
	for _, id := range ids {
		if a := v.byID[id]; a != nil && a.Status != "dead" {
			n++
		}
	}
	return n
}

// ---------- lineage ----------

type LineageIn struct {
	Run   string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	Agent string `json:"agent" jsonschema:"agent name, id, or best for the top agent by net P&L"`
	Depth int    `json:"depth,omitempty" jsonschema:"max generations to walk up and down, default 12"`
}

type LineageNode struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Depth      int     `json:"depth"`
	Via        string  `json:"via,omitempty"`
	Role       string  `json:"role"`
	Generation int     `json:"generation"`
	Origin     string  `json:"origin"`
	Status     string  `json:"status"`
	NetPnLUSD  float64 `json:"net_pnl_usd"`
	BirthEpoch int     `json:"birth_epoch"`
	DeathEpoch *int    `json:"death_epoch,omitempty"`
}

type LineageOut struct {
	Agent       string        `json:"agent"`
	Ancestors   []LineageNode `json:"ancestors"`
	Descendants []LineageNode `json:"descendants"`
}

func (s *server) lineage(ctx context.Context, _ *mcp.CallToolRequest, in LineageIn) (*mcp.CallToolResult, LineageOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, LineageOut{}, err
	}
	a, err := v.resolve(in.Agent)
	if err != nil {
		return nil, LineageOut{}, err
	}
	depth := clampLimit(in.Depth, 12, 64)
	out := LineageOut{Agent: a.ID}

	node := func(id string, d int, via, role string) LineageNode {
		n := LineageNode{ID: id, Name: id, Depth: d, Via: via, Role: role}
		if r := v.byID[id]; r != nil {
			n.Name, n.Generation, n.Origin, n.Status = r.Name, r.Generation, r.Origin, r.Status
			n.NetPnLUSD, n.BirthEpoch, n.DeathEpoch = r.NetPnLUSD, r.BirthEpoch, r.DeathEpoch
		}
		return n
	}

	// Ancestry, drawn upward: each node lists its parents beneath it.
	var up strings.Builder
	fmt.Fprintf(&up, "%s\n", lineageLabel(v, a.ID, ""))
	var walkUp func(id, prefix string, d int, path map[string]bool)
	walkUp = func(id, prefix string, d int, path map[string]bool) {
		r := v.byID[id]
		if r == nil || d > depth {
			return
		}
		type par struct{ id, role string }
		var ps []par
		if r.ParentID != nil {
			ps = append(ps, par{*r.ParentID, "parent"})
		}
		if r.SecondParentID != nil {
			ps = append(ps, par{*r.SecondParentID, "second parent"})
		}
		for i, p := range ps {
			if path[p.id] {
				continue
			}
			lastKid := i == len(ps)-1
			branch, next := "├── ", "│   "
			if lastKid {
				branch, next = "└── ", "    "
			}
			role := ""
			if len(ps) > 1 {
				role = p.role + ": "
			}
			out.Ancestors = append(out.Ancestors, node(p.id, d, id, p.role))
			fmt.Fprintf(&up, "%s%s%s\n", prefix+branch, role, lineageLabel(v, p.id, ""))
			path[p.id] = true
			walkUp(p.id, prefix+next, d+1, path)
			delete(path, p.id)
		}
	}
	walkUp(a.ID, "", 1, map[string]bool{a.ID: true})

	// Descendants, drawn downward. A crossover child is drawn in full
	// under its first parent and as a pointer under its second.
	var down strings.Builder
	fmt.Fprintf(&down, "%s\n", lineageLabel(v, a.ID, ""))
	alive := 0
	maxGen := a.Generation
	var walkDown func(id, prefix string, d int)
	walkDown = func(id, prefix string, d int) {
		if d > depth {
			return
		}
		kids := v.children[id]
		for i, k := range kids {
			r := v.byID[k]
			last := i == len(kids)-1
			branch, next := "├── ", "│   "
			if last {
				branch, next = "└── ", "    "
			}
			note := ""
			pointer := false
			if r != nil && r.SecondParentID != nil {
				if *r.SecondParentID == id && r.ParentID != nil {
					note = "crossover with " + v.shortName(*r.ParentID)
					if pointer = isDescendantOrSelf(v, *r.ParentID, a.ID); pointer {
						note += ", subtree drawn there"
					}
				} else {
					note = "crossover with " + v.shortName(*r.SecondParentID)
				}
			}
			if !pointer {
				out.Descendants = append(out.Descendants, node(k, d, id, "child"))
				if r != nil {
					if r.Status != "dead" {
						alive++
					}
					maxGen = max(maxGen, r.Generation)
				}
			}
			fmt.Fprintf(&down, "%s%s\n", prefix+branch, lineageLabel(v, k, note))
			if !pointer {
				walkDown(k, prefix+next, d+1)
			}
		}
	}
	walkDown(a.ID, "", 1)

	var w lineWriter
	w.f("Lineage of %s in run %s", v.name(a.ID), v.b.Run.ID)
	w.blank()
	if len(out.Ancestors) == 0 {
		w.f("Ancestry: none, %s is a seed.", a.Name)
	} else {
		seeds := map[string]bool{}
		for _, n := range out.Ancestors {
			if n.Origin == "seed" {
				seeds[n.Name] = true
			}
		}
		w.f("Ancestry (%s, back to %s)", plural(len(out.Ancestors), "ancestor", "ancestors"), strings.Join(sortedKeys(seeds), " and "))
		w.raw(up.String())
	}
	w.blank()
	if len(out.Descendants) == 0 {
		w.f("Descendants: none.")
	} else {
		w.f("Descendants (%d, %d alive, down to generation %d)", len(out.Descendants), alive, maxGen)
		w.raw(down.String())
	}
	return textResult(w.String()), out, nil
}

// isDescendantOrSelf reports whether id is root or below it, so a
// crossover child whose first parent is outside the tree is still drawn.
func isDescendantOrSelf(v *runView, id, root string) bool {
	seen := map[string]bool{}
	var up func(x string) bool
	up = func(x string) bool {
		if x == root {
			return true
		}
		if seen[x] {
			return false
		}
		seen[x] = true
		r := v.byID[x]
		if r == nil {
			return false
		}
		return (r.ParentID != nil && up(*r.ParentID)) || (r.SecondParentID != nil && up(*r.SecondParentID))
	}
	return up(id)
}

func lineageLabel(v *runView, id, note string) string {
	r := v.byID[id]
	if r == nil {
		return id + "  (not in this run)"
	}
	parts := []string{fmt.Sprintf("gen %d", r.Generation)}
	if r.Origin == "seed" {
		parts = append(parts, "seed")
	} else {
		parts = append(parts, fmt.Sprintf("%s, born e%d", nonEmpty(r.Origin, "born"), r.BirthEpoch))
	}
	parts = append(parts, statusOf(v, id), usdSigned(r.NetPnLUSD))
	s := fmt.Sprintf("%s (%s)  %s", r.Name, r.ID, strings.Join(parts, ", "))
	if note != "" {
		s += "  [" + note + "]"
	}
	return s
}

// ---------- proposal_trail ----------

type TrailIn struct {
	Run        string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	Agent      string `json:"agent,omitempty" jsonschema:"agent name or id: shows the proposal that created it and the proposals it parented"`
	ProposalID string `json:"proposal_id,omitempty" jsonschema:"a proposal id such as prop-ag-005-640151f2 (a unique prefix works)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"max parented proposals to list, default 10, max 100"`
}

type GateResult struct {
	Gate   string `json:"gate"`
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
}

type ProposalTrail struct {
	Proposal ProposalRecord `json:"proposal"`
	Gates    []GateResult   `json:"gates"`
}

type ParentedRow struct {
	ID        string  `json:"id"`
	Epoch     int     `json:"epoch"`
	Method    string  `json:"method"`
	Verdict   string  `json:"verdict"`
	StoppedAt string  `json:"stopped_at,omitempty"`
	ChildID   *string `json:"child_id,omitempty"`
}

type TrailOut struct {
	Focus    *ProposalTrail `json:"focus,omitempty"`
	Parented []ParentedRow  `json:"parented,omitempty"`
}

func (s *server) proposalTrail(ctx context.Context, _ *mcp.CallToolRequest, in TrailIn) (*mcp.CallToolResult, TrailOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, TrailOut{}, err
	}
	var out TrailOut
	var w lineWriter
	if id := strings.TrimSpace(in.ProposalID); id != "" {
		p, err := findProposal(v, id)
		if err != nil {
			return nil, TrailOut{}, err
		}
		out.Focus = &ProposalTrail{Proposal: *p, Gates: evalGates(p)}
		writeTrail(&w, v, out.Focus)
		return textResult(w.String()), out, nil
	}
	if strings.TrimSpace(in.Agent) == "" {
		return nil, TrailOut{}, errors.New("pass agent (name or id) or proposal_id")
	}
	a, err := v.resolve(in.Agent)
	if err != nil {
		return nil, TrailOut{}, err
	}
	if p := v.birthProp[a.ID]; p != nil {
		out.Focus = &ProposalTrail{Proposal: *p, Gates: evalGates(p)}
		w.f("How %s was born", v.name(a.ID))
		writeTrail(&w, v, out.Focus)
	} else if a.Origin == "seed" || a.ParentID == nil {
		w.f("%s is a seed: it was placed at the start of the run, not proposed.", v.name(a.ID))
	} else {
		w.f("No proposal record for %s's birth in this run.", v.name(a.ID))
	}

	var mine []ProposalRecord
	for _, p := range v.b.Proposals {
		if p.ParentID == a.ID || deref(p.SecondParentID) == a.ID {
			mine = append(mine, p)
		}
	}
	if len(mine) == 0 {
		w.blank()
		w.f("%s parented no proposals.", a.Name)
		return textResult(w.String()), out, nil
	}
	approved, stops := 0, map[string]int{}
	for _, p := range mine {
		if p.Verdict == "approved" {
			approved++
		} else {
			stops[nonEmpty(deref(p.RejectedAt), p.Verdict)]++
		}
	}
	parts := []string{}
	for _, g := range append(append([]string{}, gateOrder...), sortedKeys(stops)...) {
		if n := stops[g]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", g, n))
			delete(stops, g)
		}
	}
	w.blank()
	summary := fmt.Sprintf("As a parent: %s, %d approved", plural(len(mine), "proposal", "proposals"), approved)
	if len(parts) > 0 {
		summary += "; rejected at " + strings.Join(parts, ", ")
	}
	w.f("%s", summary)
	sort.SliceStable(mine, func(i, j int) bool { return mine[i].Epoch > mine[j].Epoch })
	limit := clampLimit(in.Limit, 10, 100)
	rows := [][]string{}
	for i, p := range mine {
		if i >= limit {
			break
		}
		row := ParentedRow{ID: p.ID, Epoch: p.Epoch, Method: p.Method, Verdict: p.Verdict, StoppedAt: deref(p.RejectedAt), ChildID: p.ChildID}
		out.Parented = append(out.Parented, row)
		result := p.Verdict
		if p.ChildID != nil {
			result += " -> " + v.shortName(*p.ChildID)
		} else if p.RejectedAt != nil {
			result += " at " + *p.RejectedAt
		}
		method := p.Method
		if p.SecondParentID != nil {
			other := *p.SecondParentID
			if other == a.ID {
				other = p.ParentID
			}
			method += " with " + v.shortName(other)
		}
		rows = append(rows, []string{fmt.Sprintf("e%d", p.Epoch), p.ID, method, result})
	}
	w.raw(table([]string{"epoch", "proposal", "method", "result"}, rows))
	if len(mine) > limit {
		w.f("... %d older proposals (raise limit to see them)", len(mine)-limit)
	}
	w.f("Pass proposal_id for the gate-by-gate verdicts of any of these.")
	return textResult(w.String()), out, nil
}

func findProposal(v *runView, id string) (*ProposalRecord, error) {
	var prefix []*ProposalRecord
	for i := range v.b.Proposals {
		p := &v.b.Proposals[i]
		if strings.EqualFold(p.ID, id) {
			return p, nil
		}
		if strings.HasPrefix(strings.ToLower(p.ID), strings.ToLower(id)) {
			prefix = append(prefix, p)
		}
	}
	switch len(prefix) {
	case 1:
		return prefix[0], nil
	case 0:
		return nil, fmt.Errorf("no proposal %q in run %s; use proposal_trail with an agent to list its proposals", id, v.b.Run.ID)
	}
	ids := []string{}
	for _, p := range prefix[:min(8, len(prefix))] {
		ids = append(ids, p.ID)
	}
	return nil, fmt.Errorf("%q matches %d proposals (%s); be more specific", id, len(prefix), strings.Join(ids, ", "))
}

// evalGates reconstructs each gate's outcome from a proposal record,
// following the gate order in internal/sim/reproduce.go.
func evalGates(p *ProposalRecord) []GateResult {
	stop := deref(p.RejectedAt)
	idx := -1
	for i, g := range gateOrder {
		if g == stop {
			idx = i
		}
	}
	if p.Verdict != "approved" && p.Verdict != "rejected" {
		return []GateResult{{Gate: "review", Status: p.Verdict}}
	}
	if p.Verdict == "rejected" && idx < 0 {
		return []GateResult{{Gate: nonEmpty(stop, "unknown"), Status: "rejected", Note: deref(p.QualityNote)}}
	}
	reached := func(i int) bool { return p.Verdict == "approved" || i <= idx }
	var out []GateResult
	for i, g := range gateOrder {
		r := GateResult{Gate: g}
		switch {
		case !reached(i):
			r.Status = "not reached"
		case i == idx:
			r.Status = "rejected"
		default:
			r.Status = "passed"
		}
		switch g {
		case "novelty":
			if r.Status == "rejected" {
				r.Note = deref(p.QualityNote)
			}
		case "quality":
			if r.Status != "not reached" {
				if p.QualityNote == nil {
					r.Status, r.Note = "skipped", "no LLM review in this run"
				} else {
					r.Note = truncate(*p.QualityNote, 240)
				}
			}
		case "adversarial":
			if r.Status != "not reached" {
				if p.BullCase == nil && p.BearCase == nil && p.Synthesis == nil {
					r.Status, r.Note = "skipped", "no bull/bear review in this run"
				} else {
					r.Note = truncate(deref(p.Synthesis), 240)
				}
			}
		case "backtest":
			if bt := p.Backtest; bt != nil && r.Status != "not reached" {
				r.Note = fmt.Sprintf("child %s vs parent %s over %s", usdSigned(bt.PnLUSD), usdSigned(bt.ParentPnLUSD), plural(bt.Trades, "trade", "trades"))
				if r.Status == "rejected" && bt.PnLUSD > 0 {
					r.Note += "; profitable, so the stop was funding (the treasury could not seed a child)"
				}
			}
		case "significance":
			if bt := p.Backtest; bt != nil && r.Status != "not reached" {
				r.Note = fmt.Sprintf("z = %.2f vs parent (rejects when z < -1.0)", bt.ZScore)
			}
		}
		out = append(out, r)
	}
	return out
}

func writeTrail(w *lineWriter, v *runView, t *ProposalTrail) {
	p := t.Proposal
	parents := v.name(p.ParentID)
	if p.SecondParentID != nil {
		parents += " x " + v.name(*p.SecondParentID)
	}
	result := p.Verdict
	if p.ChildID != nil {
		result += ", child " + v.name(*p.ChildID)
	}
	w.f("Proposal %s, epoch %d: %s of %s -> %s", p.ID, p.Epoch, nonEmpty(p.Method, "proposal"), parents, result)
	if p.Rationale != "" {
		w.f("Rationale: %s", truncate(p.Rationale, 300))
	}
	rows := make([][]string, 0, len(t.Gates))
	for i, g := range t.Gates {
		rows = append(rows, []string{fmt.Sprintf("%d", i+1), g.Gate, g.Status, g.Note})
	}
	w.raw(table([]string{"#", "gate", "result", "detail"}, rows))
	if p.BullCase != nil || p.BearCase != nil {
		w.f("Bull: %s", truncate(deref(p.BullCase), 300))
		w.f("Bear: %s", truncate(deref(p.BearCase), 300))
	}
}

// ---------- compare_agents ----------

type CompareIn struct {
	Run string `json:"run,omitempty" jsonschema:"run id from list_runs; defaults to the newest run"`
	A   string `json:"a" jsonschema:"first agent (name, id or best)"`
	B   string `json:"b" jsonschema:"second agent (name or id)"`
}

type FieldDiff struct {
	Field string `json:"field"`
	A     any    `json:"a"`
	B     any    `json:"b"`
}

type CompareOut struct {
	A        string      `json:"a"`
	B        string      `json:"b"`
	Relation string      `json:"relation"`
	Diffs    []FieldDiff `json:"diffs"`
	Same     []string    `json:"same"`
}

func (s *server) compareAgents(ctx context.Context, _ *mcp.CallToolRequest, in CompareIn) (*mcp.CallToolResult, CompareOut, error) {
	v, err := s.view(ctx, in.Run)
	if err != nil {
		return nil, CompareOut{}, err
	}
	a, err := v.resolve(in.A)
	if err != nil {
		return nil, CompareOut{}, fmt.Errorf("a: %w", err)
	}
	b, err := v.resolve(in.B)
	if err != nil {
		return nil, CompareOut{}, fmt.Errorf("b: %w", err)
	}
	out := CompareOut{A: a.ID, B: b.ID, Relation: v.relation(a, b)}
	fa, fb := flattenGenome(a), flattenGenome(b)
	keys := map[string]bool{}
	for k := range fa {
		keys[k] = true
	}
	for k := range fb {
		keys[k] = true
	}
	ordered := sortedKeys(keys)
	sort.SliceStable(ordered, func(i, j int) bool { return genomeRank(ordered[i]) < genomeRank(ordered[j]) })
	for _, k := range ordered {
		if reflect.DeepEqual(fa[k], fb[k]) {
			out.Same = append(out.Same, k)
		} else {
			out.Diffs = append(out.Diffs, FieldDiff{Field: k, A: fa[k], B: fb[k]})
		}
	}

	var w lineWriter
	w.f("%s vs %s", v.name(a.ID), v.name(b.ID))
	w.f("Relation: %s", out.Relation)
	w.blank()
	perf := [][]string{
		{"status", statusOf(v, a.ID), statusOf(v, b.ID)},
		{"generation", fmt.Sprint(a.Generation), fmt.Sprint(b.Generation)},
		{"lived", lifePhrase(a, v.lastEpoch), lifePhrase(b, v.lastEpoch)},
		{"net P&L", usdSigned(a.NetPnLUSD), usdSigned(b.NetPnLUSD)},
		{"gross P&L", usdSigned(a.GrossPnLUSD), usdSigned(b.GrossPnLUSD)},
		{"costs (LLM + infra)", usd(a.LLMCostUSD + a.InfraCostUSD), usd(b.LLMCostUSD + b.InfraCostUSD)},
		{"trades, win rate", fmt.Sprintf("%d, %s", a.TradeCount, pct(a.WinRate)), fmt.Sprintf("%d, %s", b.TradeCount, pct(b.WinRate))},
		{"children", fmt.Sprint(len(v.children[a.ID])), fmt.Sprint(len(v.children[b.ID]))},
	}
	w.raw(table([]string{"", a.Name, b.Name}, perf))
	w.blank()
	if a.ID == b.ID {
		w.f("Same agent, nothing to diff.")
		return textResult(w.String()), out, nil
	}
	if len(out.Diffs) == 0 {
		w.f("Genomes are identical (%d fields).", len(out.Same))
	} else {
		w.f("Genome differences (%d of %d fields)", len(out.Diffs), len(ordered))
		rows := [][]string{}
		for _, d := range out.Diffs {
			if d.Field == "strategist_prompt" {
				continue
			}
			rows = append(rows, []string{d.Field, truncate(val(d.A), 60), truncate(val(d.B), 60)})
		}
		if len(rows) > 0 {
			w.raw(table([]string{"field", a.Name, b.Name}, rows))
		}
		for _, d := range out.Diffs {
			if d.Field == "strategist_prompt" {
				w.f("strategist_prompt differs:")
				w.f("  %s: %q", a.Name, truncate(val(d.A), 300))
				w.f("  %s: %q", b.Name, truncate(val(d.B), 300))
			}
		}
	}
	if len(out.Same) > 0 {
		w.f("Same: %s", strings.Join(out.Same, ", "))
	}
	w.f("Config values are as of each agent's last epoch, so they include strategist tuning, not just inheritance.")
	for _, pair := range [][2]*AgentRecord{{a, b}, {b, a}} {
		parent, child := pair[0], pair[1]
		if child.ParentID != nil && *child.ParentID == parent.ID && len(child.GenomeDiff) > 0 {
			w.blank()
			w.f("At birth (e%d), %s changed from %s:", child.BirthEpoch, nonEmpty(child.Origin, "mutation"), parent.Name)
			for _, d := range child.GenomeDiff {
				w.f("  %s: %s -> %s", d.Path, val(d.From), val(d.To))
			}
		}
	}
	return textResult(w.String()), out, nil
}

// flattenGenome turns an agent's niche and genome into comparable fields.
func flattenGenome(a *AgentRecord) map[string]any {
	m := map[string]any{
		"model":                       a.Model,
		"task_type":                   a.TaskType,
		"chain":                       a.Chain,
		"strategist_prompt":           a.Genome.StrategistPrompt,
		"strategist_interval_seconds": float64(a.Genome.StrategistIntervalSeconds),
		"bandit_policies":             strings.Join(a.Genome.BanditPolicies, ", "),
	}
	rules := make([]string, len(a.Genome.LearnedRules))
	for i, r := range a.Genome.LearnedRules {
		rules[i] = r.Text
	}
	m["learned_rules"] = strings.Join(rules, " | ")
	if len(rules) == 0 {
		m["learned_rules"] = "none"
	}
	for k, x := range a.Genome.StrategyConfig {
		if i, ok := x.(int); ok {
			x = float64(i)
		}
		m["strategy_config."+k] = x
	}
	return m
}

func genomeRank(field string) int {
	switch field {
	case "model", "task_type", "chain":
		return 0
	case "strategist_prompt", "strategist_interval_seconds", "bandit_policies", "learned_rules":
		return 1
	}
	return 2
}

// relation describes how b relates to a in the family graph.
func (v *runView) relation(a, b *AgentRecord) string {
	if a.ID == b.ID {
		return "same agent"
	}
	if r := directRelation(v, a, b); r != "" {
		return r
	}
	if r := directRelation(v, b, a); r != "" {
		return r
	}
	if a.ParentID != nil && b.ParentID != nil && *a.ParentID == *b.ParentID {
		return fmt.Sprintf("siblings, both children of %s", v.name(*a.ParentID))
	}
	ua, ub := v.ancestors(a.ID), v.ancestors(b.ID)
	if d, ok := ua[b.ID]; ok {
		return fmt.Sprintf("%s is an ancestor of %s (%s up)", b.Name, a.Name, plural(d, "generation", "generations"))
	}
	if d, ok := ub[a.ID]; ok {
		return fmt.Sprintf("%s is an ancestor of %s (%s up)", a.Name, b.Name, plural(d, "generation", "generations"))
	}
	best, bestSum := "", 1<<30
	for id, da := range ua {
		if db, ok := ub[id]; ok && da+db < bestSum {
			best, bestSum = id, da+db
		}
	}
	if best != "" {
		return fmt.Sprintf("relatives: nearest common ancestor is %s (%d generations above %s, %d above %s)",
			v.name(best), ua[best], a.Name, ub[best], b.Name)
	}
	return "unrelated: they descend from different seeds"
}

func directRelation(v *runView, parent, child *AgentRecord) string {
	how := child.Origin
	switch {
	case child.ParentID != nil && *child.ParentID == parent.ID:
		if child.SecondParentID != nil {
			return fmt.Sprintf("%s is a crossover child of %s and %s, born e%d", child.Name, parent.Name, v.shortName(*child.SecondParentID), child.BirthEpoch)
		}
		return fmt.Sprintf("%s is a child of %s (%s, born e%d)", child.Name, parent.Name, nonEmpty(how, "offspring"), child.BirthEpoch)
	case child.SecondParentID != nil && *child.SecondParentID == parent.ID:
		return fmt.Sprintf("%s is a crossover child of %s and %s (second parent), born e%d", child.Name, v.shortName(deref(child.ParentID)), parent.Name, child.BirthEpoch)
	}
	return ""
}

// ancestors maps every ancestor id to its distance in generations.
func (v *runView) ancestors(id string) map[string]int {
	out := map[string]int{}
	type item struct {
		id string
		d  int
	}
	queue := []item{{id, 0}}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		r := v.byID[it.id]
		if r == nil {
			continue
		}
		for _, p := range []*string{r.ParentID, r.SecondParentID} {
			if p == nil {
				continue
			}
			if _, seen := out[*p]; seen {
				continue
			}
			out[*p] = it.d + 1
			queue = append(queue, item{*p, it.d + 1})
		}
	}
	return out
}
