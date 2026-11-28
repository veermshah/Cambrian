package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/chain"
	"github.com/veermshah/cambrian/internal/orchestrator"
)

// backtestEpochs is how many recent epochs an offspring is backtested on
// against its parent before it gets capital.
const backtestEpochs = 6

// zRejectBelow rejects an offspring whose backtest is significantly worse
// than its parent's on the same window (paired z-score over 4-hour
// buckets). A child need not beat its parent to be born: diversity
// comes from children that are different, not only better.
const zRejectBelow = -1.0

// noveltyMinDistance rejects a child whose genome is a near-duplicate
// of a living agent in the same niche (ShinkaEvolve-style novelty
// rejection, deterministic instead of embedding-based).
const noveltyMinDistance = 0.02

// reproduce draws parents with the production proposer, runs each
// proposal through the gates and spawns the survivors. Returns the ids
// born this epoch.
func (r *Runner) reproduce(ctx context.Context, e int) []string {
	live := r.living()
	if len(live) >= r.cfg.MaxPopulation {
		return []string{}
	}
	state := orchestrator.EpochState{
		EpochID: fmt.Sprintf("epoch-%d", e), StartedAt: r.now,
		Genomes: map[string]agent.AgentGenome{}, CarriedDebt: map[string]float64{},
	}
	for _, a := range live {
		state.Snapshots = append(state.Snapshots, r.snapshot(a))
		state.Genomes[a.rec.ID] = a.genome
		state.SwarmGenomes = append(state.SwarmGenomes, a.genome)
	}
	cfg := orchestrator.DefaultReproductionConfig()
	cfg.Selector = r.cfg.Selector
	cfg.FitnessTemperatureUSD = 3 // agents here carry ~$100, not thousands
	proposals := orchestrator.ProposeOffspring(r.rng, cfg, state)

	born := []string{}
	for _, p := range proposals {
		if len(r.living()) >= r.cfg.MaxPopulation {
			break
		}
		parent := r.byID[p.ParentID]
		var second *simAgent
		if p.SecondParentID != "" {
			second = r.byID[p.SecondParentID]
		}
		child := p.Candidate
		child.StrategistPrompt = stripMarkers(child.StrategistPrompt)
		method := string(p.EvolutionMethod)
		if method == "" {
			method = "mutation"
		}
		pr := ProposalRecord{
			ID: p.ProposalID, Epoch: e, ParentID: p.ParentID, Method: method,
			Verdict: "rejected", Rationale: r.proposalSentence(parent, second, method),
		}
		if second != nil {
			pr.SecondParentID = strPtr(second.rec.ID)
		}

		// Reflective mutation (GEPA-style): with a model available, the
		// child's strategy prompt is rewritten from the parent's own
		// decisions and the swarm's lessons, not just perturbed.
		summary := mutationSummary(parent.genome, child)
		if r.orchLLM != nil && method == "mutation" {
			if np, ok := r.reflect(ctx, parent); ok {
				child.StrategistPrompt = np
				summary = strings.TrimSpace(summary + " Strategy prompt rewritten by reflection on the parent's decisions.")
			}
		}

		if reason := r.noveltyReject(child); reason != "" {
			pr.RejectedAt = strPtr("novelty")
			pr.QualityNote = strPtr(reason)
			r.reject(e, &pr, parent, "novelty: "+reason)
			continue
		}
		if r.orchLLM != nil {
			swarm := r.swarmContext()
			q, err := orchestrator.QualityCheck(ctx, r.orchLLM, child, swarm, 1024)
			if err == nil {
				r.llmCalls++
				r.llmSpend += q.CostUSD
				pr.QualityNote = strPtr(q.Reasoning)
				if q.Verdict == orchestrator.VerdictReject {
					pr.RejectedAt = strPtr("quality")
					r.reject(e, &pr, parent, "quality check")
					continue
				}
			}
			adv, err := orchestrator.AdversarialReview(ctx, r.orchLLM, child, swarm, 1024)
			if err == nil {
				r.llmCalls += 3
				r.llmSpend += adv.CostUSD
				pr.BullCase, pr.BearCase, pr.Synthesis = strPtr(adv.BullCase), strPtr(adv.BearCase), strPtr(adv.Synthesis)
				if adv.Verdict == orchestrator.AdversarialReject {
					pr.RejectedAt = strPtr("adversarial")
					r.reject(e, &pr, parent, "adversarial review")
					continue
				}
			}
		}

		bt := r.backtest(ctx, e, parent.genome, child)
		pr.Backtest = &bt
		if bt.PnLUSD <= 0 {
			pr.RejectedAt = strPtr("backtest")
			r.reject(e, &pr, parent, fmt.Sprintf("backtest lost %s", usd(bt.PnLUSD)))
			continue
		}
		if bt.ZScore < zRejectBelow {
			pr.RejectedAt = strPtr("significance")
			r.reject(e, &pr, parent, fmt.Sprintf("significantly worse than parent (z=%.2f)", bt.ZScore))
			continue
		}

		// Children start on half a seed's capital, funded by the treasury
		// that profit sweeps and dead agents' balances refill.
		capital := r.cfg.StartingCapitalUSD / 2
		if r.treasury < capital {
			pr.RejectedAt = strPtr("backtest")
			r.reject(e, &pr, parent, "treasury cannot fund a child")
			continue
		}
		origin := "mutation"
		if second != nil {
			origin = "crossover"
		}
		ca, err := r.spawn(child, origin, parent, second, capital, e+1)
		if err != nil {
			pr.RejectedAt = strPtr("quality")
			r.reject(e, &pr, parent, "child genome failed to build: "+err.Error())
			continue
		}
		r.treasury -= capital
		ca.rec.MutationSummary = strPtr(summary)
		pr.Verdict = "approved"
		pr.ChildID = strPtr(ca.rec.ID)
		r.bundle.Proposals = append(r.bundle.Proposals, pr)
		born = append(born, ca.rec.ID)
		how := "mutated from " + parent.rec.Name
		if second != nil {
			how = fmt.Sprintf("crossed %s with %s", parent.rec.Name, second.rec.Name)
		}
		r.event(e, "birth", &ca.rec.ID, fmt.Sprintf("%s born (%s, gen %d, %s): %s", ca.rec.Name, how, child.Generation, shortModel(child.StrategistModel), summary))
	}
	return born
}

func (r *Runner) reject(e int, pr *ProposalRecord, parent *simAgent, why string) {
	r.bundle.Proposals = append(r.bundle.Proposals, *pr)
	r.event(e, "proposal_rejected", &parent.rec.ID, fmt.Sprintf("Offspring of %s rejected at %s", parent.rec.Name, why))
}

func (r *Runner) swarmContext() orchestrator.SwarmContext {
	var gs []agent.AgentGenome
	var sums []orchestrator.GenomeSummary
	for _, a := range r.living() {
		gs = append(gs, a.genome)
		sums = append(sums, orchestrator.GenomeSummary{
			AgentID: a.rec.ID, Name: a.rec.Name, TaskType: a.genome.TaskType,
			Chain: a.genome.Chain, Model: a.genome.StrategistModel, Generation: a.genome.Generation,
		})
	}
	return orchestrator.SwarmContext{DiversityScore: orchestrator.DiversityScore(gs), ExistingGenomes: sums}
}

// noveltyReject returns a reason when a living agent in the child's
// niche has a near-identical config and the same strategy prompt.
func (r *Runner) noveltyReject(child agent.AgentGenome) string {
	niche := child.TaskType + "|" + child.Chain + "|" + child.StrategistModel
	for _, a := range r.living() {
		if a.rec.Niche != niche || stripMarkers(a.genome.StrategistPrompt) != stripMarkers(child.StrategistPrompt) {
			continue
		}
		if d := configDistance(a.genome.StrategyConfig, child.StrategyConfig); d < noveltyMinDistance {
			return fmt.Sprintf("near-duplicate of %s (config distance %.3f)", a.rec.Name, d)
		}
	}
	return ""
}

// configDistance is the mean relative difference over numeric keys.
func configDistance(a, b map[string]interface{}) float64 {
	n, sum := 0, 0.0
	for k, va := range a {
		fa, ok1 := va.(float64)
		fb, ok2 := b[k].(float64)
		if !ok1 || !ok2 {
			continue
		}
		den := math.Max(math.Max(math.Abs(fa), math.Abs(fb)), 1e-9)
		sum += math.Abs(fa-fb) / den
		n++
	}
	if n == 0 {
		return 1
	}
	return sum / float64(n)
}

// backtest replays parent and child (fast loop only, no LLM) over the
// last backtestEpochs epochs, each on its own fresh copy of the market
// so they face identical opportunities, and compares 4-hour P&L buckets.
func (r *Runner) backtest(ctx context.Context, e int, parent, child agent.AgentGenome) BacktestView {
	ticksPerEpoch := int(r.cfg.EpochHours * float64(time.Hour) / float64(r.market.Step))
	to := e * ticksPerEpoch
	from := to - backtestEpochs*ticksPerEpoch
	if from < 0 {
		from = 0
	}
	bucket := int(4 * time.Hour / r.market.Step)
	pb, pt := r.replay(ctx, parent, from, to, bucket)
	cb, ct := r.replay(ctx, child, from, to, bucket)
	var sum, sumSq float64
	n := len(cb)
	if len(pb) < n {
		n = len(pb)
	}
	var cTotal, pTotal float64
	for i := 0; i < n; i++ {
		d := cb[i] - pb[i]
		sum += d
		sumSq += d * d
		cTotal += cb[i]
		pTotal += pb[i]
	}
	z := 0.0
	if n > 1 {
		mean := sum / float64(n)
		v := (sumSq - float64(n)*mean*mean) / float64(n-1)
		if v > 1e-12 {
			z = mean / math.Sqrt(v/float64(n))
		}
	}
	return BacktestView{PnLUSD: round2(cTotal), ParentPnLUSD: round2(pTotal), ZScore: round2(z), Trades: ct + 0*pt}
}

// replay runs one genome alone on fresh chains over [from, to) and
// returns net P&L per bucket (after execution costs, gas and rent) and
// the trade count.
func (r *Runner) replay(ctx context.Context, g agent.AgentGenome, from, to, bucket int) ([]float64, int) {
	chains := map[string]*SimChain{
		"solana": NewSimChain("solana", r.market, r.cfg.Seed+11),
		"base":   NewSimChain("base", r.market, r.cfg.Seed+12),
	}
	clients := map[string]chain.ChainClient{"solana": chains["solana"], "base": chains["base"]}
	wallets := map[string]*chain.Wallet{"solana": {Chain: "solana", Address: "bt"}, "base": {Chain: "base", Address: "bt"}}
	var now time.Time
	clock := func() time.Time { return now }
	// Warm the loan book up to the window start.
	for i := 0; i < from; i += 4 {
		for _, c := range chains {
			c.Advance(i)
		}
	}
	task, err := buildTask(g, clients, wallets, clock, r.cfg.StartingCapitalUSD)
	if err != nil {
		return nil, 0
	}
	var out []float64
	last := taskEquity(ctx, task, 0)
	liq, exec, trades := 0.0, 0.0, 0
	rentPerTick := rentPerDayUSD / (24 * float64(time.Hour/r.market.Step))
	acc := 0.0
	for i := from; i < to && i < len(r.market.Ticks); i++ {
		now = r.market.Ticks[i].At
		for _, c := range chains {
			c.Advance(i)
		}
		trs, _ := task.RunTick(ctx)
		for _, tr := range trs {
			exec += tradeCost(tr)
			if tr.TradeType == "liquidation" {
				liq += tr.PnL
			}
			trades++
		}
		acc -= rentPerTick
		if (i-from+1)%bucket == 0 {
			eq := taskEquity(ctx, task, liq)
			gas := 0.0
			for _, c := range chains {
				gas += c.DrainCosts()["bt"]
			}
			out = append(out, eq-last-exec-gas+acc)
			last, exec, acc = eq, 0, 0
		}
	}
	return out, trades
}

// reflect asks the orchestrator model to rewrite a parent's strategy
// prompt from its recent decisions and the swarm's lessons.
func (r *Runner) reflect(ctx context.Context, parent *simAgent) (string, bool) {
	var notes []string
	for i := len(r.bundle.Decisions) - 1; i >= 0 && len(notes) < 4; i-- {
		d := r.bundle.Decisions[i]
		if d.AgentID == parent.rec.ID {
			notes = append(notes, d.Reasoning)
		}
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"task_type":        parent.genome.TaskType,
		"chain":            parent.genome.Chain,
		"current_prompt":   stripMarkers(parent.genome.StrategistPrompt),
		"strategy_config":  parent.genome.StrategyConfig,
		"net_pnl_by_epoch": parent.epochNets,
		"recent_decisions": notes,
		"swarm_lessons":    r.recentLessons(4),
	})
	resp, err := r.orchLLM.Complete(ctx, reflectSystem, string(payload), 1024)
	if err != nil {
		return "", false
	}
	r.llmCalls++
	r.llmSpend += resp.CostUSD
	np := strings.TrimSpace(resp.Content)
	np = strings.Trim(np, "\"`")
	if np == "" || len(np) > 900 {
		return "", false
	}
	return np, true
}

const reflectSystem = `You evolve the strategy prompt of one DeFi trading agent in an evolutionary swarm.
You get the agent's current prompt, its config, its net P&L per epoch, its recent decisions,
and lessons from agents in the swarm that died. Write an improved strategy prompt for its
child: keep what worked, change what the evidence says failed, and make one clear,
testable change in approach. 2 to 4 sentences, second person, no preamble, no markdown.
Output only the new prompt.`

// mutationSummary describes the parent-to-child change in a sentence.
func mutationSummary(p, c agent.AgentGenome) string {
	d := diffGenomes(p, c)
	if len(d) == 0 {
		return "Inherited the parent's genome unchanged."
	}
	var parts []string
	for _, x := range d {
		if len(parts) == 4 {
			parts = append(parts, fmt.Sprintf("and %d more", len(d)-4))
			break
		}
		name := strings.TrimPrefix(x.Path, "strategy_config.")
		switch x.Path {
		case "strategist_prompt":
			parts = append(parts, "new strategy prompt")
		case "bandit_policies":
			parts = append(parts, fmt.Sprintf("bandit arms %v", x.To))
		default:
			parts = append(parts, fmt.Sprintf("%s %s → %s", strings.ReplaceAll(name, "_", " "), fmtVal(x.From), fmtVal(x.To)))
		}
	}
	return strings.Join(parts, "; ") + "."
}

func fmtVal(v interface{}) string {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e9 {
			return fmt.Sprintf("%.0f", x)
		}
		return fmt.Sprintf("%.4g", x)
	case string:
		return shortModel(x)
	case nil:
		return "none"
	}
	return fmt.Sprint(v)
}

// holdout scores the evolved archive against the untouched seed
// generation on the sealed window, at equal headcount and capital: the
// best living elite of each MAP-Elites niche, as many as there were
// seeds. Each group trades together on its own fresh copy of the market,
// so two agents in one niche compete as they would live.
func (r *Runner) holdout(ctx context.Context) error {
	from, to := r.evoTicks, len(r.market.Ticks)
	res := HoldoutResult{
		Start: iso(r.market.Ticks[from].At), End: iso(r.market.Ticks[to-1].At),
		Evolved: []HoldoutEntry{}, Seeds: []HoldoutEntry{},
	}
	var evolved, seeds []agent.AgentGenome
	var evolvedIDs, seedIDs []string
	// Equal headcount and capital: the archive's best elites, one per
	// niche, as many as there were seeds.
	for _, a := range r.archiveElites(len(r.cfg.Seeds)) {
		evolved = append(evolved, a.genome)
		evolvedIDs = append(evolvedIDs, a.rec.ID)
	}
	for _, a := range r.agents {
		if a.rec.Origin == "seed" {
			seeds = append(seeds, seedGenome(seedFor(r.cfg.Seeds, a.genome.Name)))
			seedIDs = append(seedIDs, a.rec.ID)
		}
	}
	ev, en := r.replayGroup(ctx, evolved, from, to)
	sv, sn := r.replayGroup(ctx, seeds, from, to)
	var se, ss float64
	for i, id := range evolvedIDs {
		res.Evolved = append(res.Evolved, HoldoutEntry{AgentID: id, NetPnLUSD: round2(ev[i]), Trades: en[i]})
		se += ev[i]
	}
	for i, id := range seedIDs {
		res.Seeds = append(res.Seeds, HoldoutEntry{AgentID: id, NetPnLUSD: round2(sv[i]), Trades: sn[i]})
		ss += sv[i]
	}
	if len(ev) > 0 {
		res.EvolvedMeanUSD = round2(se / float64(len(ev)))
	}
	if len(sv) > 0 {
		res.SeedsMeanUSD = round2(ss / float64(len(sv)))
	}
	t0, t1 := r.market.Ticks[from], r.market.Ticks[to-1]
	c := r.cfg.StartingCapitalUSD
	res.BuyAndHoldUSD = round2(c/2*(t1.SOL/t0.SOL-1) + c/2*(t1.ETH/t0.ETH-1))
	r.bundle.Holdout = res
	r.event(r.cfg.Epochs, "milestone", nil, fmt.Sprintf("Sealed holdout: evolved agents averaged %s, seeds %s, buy-and-hold %s per $%.0f.",
		usd(res.EvolvedMeanUSD), usd(res.SeedsMeanUSD), usd(res.BuyAndHoldUSD), c))
	return nil
}

// replayGroup runs genomes together (fast loop only, no LLM) on fresh
// shared chains over [from, to), each with a seed's capital, and returns
// each one's net P&L after execution costs, gas and rent, and its trade
// count.
func (r *Runner) replayGroup(ctx context.Context, gs []agent.AgentGenome, from, to int) ([]float64, []int) {
	chains := map[string]*SimChain{
		"solana": NewSimChain("solana", r.market, r.cfg.Seed+21),
		"base":   NewSimChain("base", r.market, r.cfg.Seed+22),
	}
	clients := map[string]chain.ChainClient{"solana": chains["solana"], "base": chains["base"]}
	for i := 0; i < from; i += 4 {
		for _, c := range chains {
			c.Advance(i)
		}
	}
	var now time.Time
	clock := func() time.Time { return now }
	type runner struct {
		task       tasks.Task
		addr       string
		start, liq float64
		exec       float64
		trades     int
	}
	rs := make([]*runner, len(gs))
	for i, g := range gs {
		addr := fmt.Sprintf("ho-%d", i)
		wallets := map[string]*chain.Wallet{"solana": {Chain: "solana", Address: addr}, "base": {Chain: "base", Address: addr}}
		t, err := buildTask(g, clients, wallets, clock, r.cfg.StartingCapitalUSD)
		if err != nil {
			rs[i] = &runner{addr: addr}
			continue
		}
		rs[i] = &runner{task: t, addr: addr, start: taskEquity(ctx, t, 0)}
	}
	for i := from; i < to && i < len(r.market.Ticks); i++ {
		now = r.market.Ticks[i].At
		for _, c := range chains {
			c.Advance(i)
		}
		for _, k := range r.rng.Perm(len(rs)) {
			x := rs[k]
			if x.task == nil {
				continue
			}
			trs, _ := x.task.RunTick(ctx)
			for _, tr := range trs {
				x.exec += tradeCost(tr)
				if tr.TradeType == "liquidation" {
					x.liq += tr.PnL
				}
				x.trades++
			}
		}
	}
	gas := map[string]float64{}
	for _, c := range chains {
		for a, v := range c.DrainCosts() {
			gas[a] += v
		}
	}
	days := float64(to-from) * float64(r.market.Step) / float64(24*time.Hour)
	nets := make([]float64, len(rs))
	counts := make([]int, len(rs))
	for i, x := range rs {
		if x.task == nil {
			continue
		}
		eq := taskEquity(ctx, x.task, x.liq)
		nets[i] = eq - x.start - x.exec - gas[x.addr] - rentPerDayUSD*days
		counts[i] = x.trades
	}
	return nets, counts
}

// archiveElites returns the best living agent of each niche by lifetime
// net, best niches first, at most n.
func (r *Runner) archiveElites(n int) []*simAgent {
	best := map[string]*simAgent{}
	for _, a := range r.living() {
		if cur, ok := best[a.rec.Niche]; !ok || a.balance-a.capital > cur.balance-cur.capital {
			best[a.rec.Niche] = a
		}
	}
	var out []*simAgent
	for _, a := range best {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		di, dj := out[i].balance-out[i].capital, out[j].balance-out[j].capital
		if di != dj {
			return di > dj
		}
		return out[i].rec.ID < out[j].rec.ID
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func seedFor(seeds []Seed, name string) Seed {
	for _, s := range seeds {
		if s.Name == name {
			return s
		}
	}
	return seeds[0]
}

func sumF(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}

// --- small helpers ---------------------------------------------------------

func iso(t time.Time) string   { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
func round2(f float64) float64 { return math.Round(f*100) / 100 }
func round6(f float64) float64 { return math.Round(f*1e6) / 1e6 }

func usd(f float64) string {
	if f < 0 {
		return fmt.Sprintf("-$%.2f", -f)
	}
	return fmt.Sprintf("$%.2f", f)
}

func shortModel(m string) string {
	switch {
	case strings.Contains(m, "opus"):
		return "Opus"
	case strings.Contains(m, "sonnet"):
		return "Sonnet"
	case strings.Contains(m, "haiku"):
		return "Haiku"
	}
	return m
}

func humanReason(r string) string {
	switch r {
	case "balance_below_minimum":
		return "ran out of money"
	case "max_drawdown_exceeded":
		return "drawdown over 40%"
	case "consecutive_losing_epochs":
		return "five losing epochs in a row"
	case "operating_debt_exceeded":
		return "could not pay its costs"
	case "strategy_regime_mismatch":
		return "its strategist called a regime mismatch"
	case "solvent_but_weak":
		return "solvent but not earning"
	}
	return strings.ReplaceAll(r, "_", " ")
}

func jsonUnmarshal(b []byte, v interface{}) error { return json.Unmarshal(b, v) }

func parseSignal(raw string) (string, error) {
	i, j := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if i < 0 || j <= i {
		return "", fmt.Errorf("no json")
	}
	var v struct {
		ActionSignal string `json:"action_signal"`
	}
	if err := json.Unmarshal([]byte(raw[i:j+1]), &v); err != nil {
		return "", err
	}
	switch v.ActionSignal {
	case "continue", "pause", "aggressive", "defensive":
		return v.ActionSignal, nil
	}
	return "continue", nil
}

// proposalSentence explains a proposal in a sentence for the site.
func (r *Runner) proposalSentence(parent, second *simAgent, method string) string {
	if parent == nil {
		return method
	}
	net := parent.balance - parent.capital
	kids := len(parent.rec.Children)
	if second != nil {
		return fmt.Sprintf("Crossover of %s (net %s, %d children) with %s, the elite of another niche, so the child can combine modules from both.",
			parent.rec.Name, usd(net), kids, second.rec.Name)
	}
	return fmt.Sprintf("Mutation of %s, picked by clade sampling: it is at %s net with %d children so far, and its lineage record is %d winning and %d losing epochs.",
		parent.rec.Name, usd(net), kids, parent.rec.CladeWins, parent.rec.CladeLosses)
}
