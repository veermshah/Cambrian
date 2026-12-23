package sim

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/chain"
	"github.com/veermshah/cambrian/internal/llm"
	"github.com/veermshah/cambrian/internal/orchestrator"
)

// Seed is one first-generation agent.
type Seed struct {
	Name     string
	TaskType string
	Chain    string
	Model    string
}

// DefaultSeeds covers all four tasks on both chains, with strategist
// models spread across the Claude 5.5 family.
func DefaultSeeds() []Seed {
	return []Seed{
		{"yield-sol", "cross_chain_yield", "solana", "claude-haiku-5-5"},
		{"yield-base", "cross_chain_yield", "base", "claude-haiku-5-5"},
		{"lp-sol", "liquidity_provision", "solana", "claude-sonnet-5-5"},
		{"lp-base", "liquidity_provision", "base", "claude-haiku-5-5"},
		{"liq-sol", "liquidation_hunting", "solana", "claude-opus-5-5"},
		{"liq-base", "liquidation_hunting", "base", "claude-sonnet-5-5"},
		{"momo-sol", "momentum", "solana", "claude-haiku-5-5"},
		{"momo-base", "momentum", "base", "claude-haiku-5-5"},
	}
}

// Brain modes for Config.Brain.
const (
	BrainClaude  = "claude"
	BrainOffline = "offline"
)

// Config parameterises a run.
type Config struct {
	Seed               uint64
	Epochs             int
	EpochHours         float64
	HoldoutDays        int
	StartingCapitalUSD float64
	TreasuryUSD        float64
	MaxPopulation      int
	Brain              string
	OrchestratorModel  string
	Selector           string
	BudgetUSD          float64
	Start              time.Time
	Seeds              []Seed
	Title              string
	Logf               func(format string, args ...any)
	OnEpoch            func(done int) // called after each epoch, for progress
}

func (c *Config) defaults() {
	if c.Epochs <= 0 {
		c.Epochs = 30
	}
	if c.EpochHours <= 0 {
		c.EpochHours = 24
	}
	if c.HoldoutDays <= 0 {
		c.HoldoutDays = 10
	}
	if c.StartingCapitalUSD <= 0 {
		c.StartingCapitalUSD = 1000
	}
	if c.TreasuryUSD <= 0 {
		c.TreasuryUSD = 12000
	}
	if c.MaxPopulation <= 0 {
		c.MaxPopulation = 32
	}
	if c.Brain == "" {
		c.Brain = BrainOffline
	}
	if c.OrchestratorModel == "" {
		c.OrchestratorModel = "claude-opus-5-5"
	}
	if c.Selector == "" {
		c.Selector = orchestrator.SelectorClade
	}
	if c.Start.IsZero() {
		c.Start = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	}
	if len(c.Seeds) == 0 {
		c.Seeds = DefaultSeeds()
	}
	if c.Logf == nil {
		c.Logf = func(string, ...any) {}
	}
}

// Runner executes one run.
type Runner struct {
	cfg       Config
	rng       *rand.Rand
	market    *Market
	chains    map[string]*SimChain
	clients   map[string]chain.ChainClient
	now       time.Time
	agents    []*simAgent
	byID      map[string]*simAgent
	usedNames map[string]bool
	bundle    *Bundle
	treasury  float64
	lessons   []string
	orchLLM   llm.LLMClient
	llmCalls  int
	llmSpend  float64
	nextID    int
	evoTicks  int // ticks used for evolution; holdout follows
}

// NewRunner prepares a run. For BrainClaude the llm registry must
// already be configured with an Anthropic key.
func NewRunner(cfg Config) (*Runner, error) {
	cfg.defaults()
	r := &Runner{
		cfg:       cfg,
		rng:       rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0xa5a5a5a5)),
		byID:      map[string]*simAgent{},
		usedNames: map[string]bool{},
	}
	days := int(math.Ceil(float64(cfg.Epochs)*cfg.EpochHours/24)) + cfg.HoldoutDays
	r.market = GenerateMarket(MarketConfig{Seed: cfg.Seed, Start: cfg.Start, Days: days})
	r.evoTicks = int(float64(cfg.Epochs) * cfg.EpochHours * float64(time.Hour) / float64(r.market.Step))
	r.chains = map[string]*SimChain{
		"solana": NewSimChain("solana", r.market, cfg.Seed+1),
		"base":   NewSimChain("base", r.market, cfg.Seed+2),
	}
	r.clients = map[string]chain.ChainClient{"solana": r.chains["solana"], "base": r.chains["base"]}
	r.treasury = cfg.TreasuryUSD
	if cfg.Brain == BrainClaude {
		c, err := llm.Get(cfg.OrchestratorModel)
		if err != nil {
			return nil, fmt.Errorf("sim: orchestrator model: %w", err)
		}
		r.orchLLM = c
	}
	return r, nil
}

func (r *Runner) clock() time.Time { return r.now }

// brainFor returns the strategist client for a model.
func (r *Runner) brainFor(model string) (llm.LLMClient, error) {
	if r.cfg.Brain == BrainClaude {
		return llm.Get(model)
	}
	return NewOfflineBrain(model, r.rng.Uint64()), nil
}

func (r *Runner) newID() string {
	r.nextID++
	return fmt.Sprintf("ag-%03d", r.nextID)
}

func seedGenome(s Seed) agent.AgentGenome {
	return agent.AgentGenome{
		Name:                      s.Name,
		TaskType:                  s.TaskType,
		Chain:                     s.Chain,
		StrategyConfig:            tasks.DefaultConfig(s.TaskType, s.Chain),
		StrategistPrompt:          seedPrompt(s.TaskType),
		StrategistModel:           s.Model,
		StrategistIntervalSeconds: 8 * 3600,
		BanditPolicies:            []string{"default", "defensive"},
		ReproductionPolicy: agent.ReproductionPolicy{
			MinProfitableEpochs:       2,
			MinRealizedNetProfitUSD:   0.5,
			OffspringSeedCapitalUSD:   1.0,
			OffspringAPIReserveUSD:    0.25,
			OffspringFailureBufferUSD: 0.25,
			MaxDescendantsPerEpoch:    1,
			AllowModelMutation:        true,
			AllowChainMutation:        true,
			AllowTaskTypeMutation:     true,
		},
		CostPolicy: agent.CostPolicy{MonthlyLLMBudgetUSD: 5, MonthlyInfraRentBudgetUSD: 2},
	}
}

func seedPrompt(task string) string {
	switch task {
	case "cross_chain_yield":
		return "You allocate idle USDC across lending markets on Solana and Base. Move only when the rate gain beats bridge and switching costs."
	case "liquidity_provision":
		return "You run a concentrated liquidity position. Widen the band when volatility rises, tighten it when the market is calm."
	case "liquidation_hunting":
		return "You liquidate under-collateralized loans. Take only loans whose bonus clears gas with margin; other hunters race you."
	case "momentum":
		return "You trade breakouts on one pair. Enter on confirmed moves, cut losers fast, and avoid chop."
	}
	return "You are a strategist."
}

// spawn creates and registers an agent.
func (r *Runner) spawn(g agent.AgentGenome, origin string, parent, second *simAgent, capital float64, epoch int) (*simAgent, error) {
	id := r.newID()
	wallet := &chain.Wallet{Chain: g.Chain, Address: "w-" + id}
	wallets := map[string]*chain.Wallet{
		"solana": {Chain: "solana", Address: "w-" + id},
		"base":   {Chain: "base", Address: "w-" + id},
	}
	task, err := buildTask(g, r.clients, wallets, r.clock, capital)
	if err != nil {
		return nil, err
	}
	brain, err := r.brainFor(g.StrategistModel)
	if err != nil {
		return nil, err
	}
	store := &decisionStore{}
	a := &simAgent{
		genome:      g,
		wallet:      wallet,
		task:        task,
		store:       store,
		status:      "active",
		capital:     capital,
		balance:     capital,
		peakBalance: capital,
	}
	a.genus = len(r.agents) // seeds found a genus each, in order
	if parent != nil {
		a.genus = parent.genus
	}
	display := binomial(a.genus, r.cfg.Seed, id, r.usedNames)
	a.strat = &agent.Strategist{
		AgentID: id, AgentName: display, Genome: g, LLM: brain, Task: task,
		Store: store, MaxOutputTokens: 1024,
	}
	a.lastEquity = taskEquity(context.Background(), task, 0)
	a.nextStrategist = r.now.Add(time.Duration(30+r.rng.IntN(240)) * time.Minute)
	rec := &AgentRecord{
		ID: id, Name: display, Origin: origin, Generation: g.Generation,
		BirthEpoch: epoch, Status: "active",
		TaskType: g.TaskType, Chain: g.Chain, Model: g.StrategistModel,
		Niche:      g.TaskType + "|" + g.Chain + "|" + g.StrategistModel,
		CapitalUSD: capital, GenomeDiff: []DiffEntry{}, Children: []string{},
		Equity: []EquityPoint{},
	}
	if parent != nil {
		rec.ParentID = strPtr(parent.rec.ID)
		rec.GenomeDiff = diffGenomes(parent.genome, g)
		parent.rec.Children = append(parent.rec.Children, id)
	}
	if second != nil {
		rec.SecondParentID = strPtr(second.rec.ID)
		second.rec.Children = append(second.rec.Children, id)
	}
	a.rec = rec
	r.agents = append(r.agents, a)
	r.byID[id] = a
	r.bundle.Agents = append(r.bundle.Agents, rec)
	return a, nil
}

// Run executes the evolution epochs, then the sealed holdout, and
// returns the bundle.
func (r *Runner) Run(ctx context.Context) (*Bundle, error) {
	r.bundle = &Bundle{
		SchemaVersion: 1,
		Events:        []RunEvent{},
		Decisions:     []DecisionRecord{},
		Proposals:     []ProposalRecord{},
		Lessons:       []Lesson{},
		Archive:       []ArchiveSnapshot{},
	}
	r.now = r.market.Ticks[0].At
	for _, s := range r.cfg.Seeds {
		if _, err := r.spawn(seedGenome(s), "seed", nil, nil, r.cfg.StartingCapitalUSD, 1); err != nil {
			return nil, fmt.Errorf("sim: seed %s: %w", s.Name, err)
		}
		r.treasury -= r.cfg.StartingCapitalUSD
	}
	r.event(1, "milestone", nil, fmt.Sprintf("Run starts with %d seed agents across 4 tasks, 2 chains and 3 Claude models.", len(r.cfg.Seeds)))

	ticksPerEpoch := int(r.cfg.EpochHours * float64(time.Hour) / float64(r.market.Step))
	for e := 1; e <= r.cfg.Epochs; e++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		startTick := (e - 1) * ticksPerEpoch
		endTick := startTick + ticksPerEpoch
		if err := r.runTicks(ctx, e, startTick, endTick, r.living(), true); err != nil {
			return nil, err
		}
		r.closeEpoch(ctx, e, startTick, endTick-1)
		r.cfg.Logf("epoch %2d  alive %2d  spend $%.3f", e, len(r.living()), r.llmSpend)
		if r.cfg.OnEpoch != nil {
			r.cfg.OnEpoch(e)
		}
	}
	r.finishAgents()
	if err := r.holdout(ctx); err != nil {
		return nil, err
	}
	r.fillMeta()
	return r.bundle, nil
}

func (r *Runner) living() []*simAgent {
	var out []*simAgent
	for _, a := range r.agents {
		if a.status != "dead" {
			out = append(out, a)
		}
	}
	return out
}

// runTicks advances the market and every agent tick by tick.
func (r *Runner) runTicks(ctx context.Context, epoch, from, to int, pop []*simAgent, withStrategist bool) error {
	for i := from; i < to && i < len(r.market.Ticks); i++ {
		r.now = r.market.Ticks[i].At
		for _, c := range r.chains {
			c.Advance(i)
		}
		// Shuffle so no agent always wins liquidation races.
		order := r.rng.Perm(len(pop))
		for _, k := range order {
			a := pop[k]
			trades, err := a.task.RunTick(ctx)
			if err != nil {
				continue // a failed quote or call is skipped, as in the live runner
			}
			for _, tr := range trades {
				a.execSince += tradeCost(tr)
				switch tr.TradeType {
				case "liquidation":
					a.liqPnL += tr.PnL
					a.closed++
					a.wins++
				case "momentum_exit", "lp_close":
					a.closed++
					if tr.PnL > 0 {
						a.wins++
					}
				}
				a.rec.TradeCount++
			}
			if withStrategist && !r.now.Before(a.nextStrategist) {
				r.think(ctx, epoch, a)
			}
		}
	}
	return nil
}

// think runs one strategist cycle for an agent.
func (r *Runner) think(ctx context.Context, epoch int, a *simAgent) {
	interval := time.Duration(a.genome.StrategistIntervalSeconds) * time.Second
	if interval < time.Hour {
		interval = time.Hour
	}
	a.nextStrategist = r.now.Add(interval)
	a.strat.Lessons = r.recentLessons(3)
	a.strat.Genome = a.genome
	if err := a.strat.Run(ctx); err != nil {
		if errors.Is(err, llm.ErrSpendCap) {
			r.cfg.Logf("spend cap reached; strategists stop calling the model")
		}
		return
	}
	for _, d := range a.store.drain() {
		r.llmCalls++
		r.llmSpend += d.CostUSD
		a.llmSinceEpoch += d.CostUSD
		changes := map[string]interface{}{}
		if len(d.ConfigChanges) > 0 {
			_ = jsonUnmarshal(d.ConfigChanges, &changes)
			// Lamarckian inheritance: tuned values become part of the
			// genome children inherit.
			for k, v := range changes {
				if _, ok := a.genome.StrategyConfig[k]; ok {
					a.genome.StrategyConfig[k] = v
				}
			}
		}
		signal := "continue"
		if p, err := parseSignal(d.OutputRaw); err == nil && p != "" {
			signal = p
		}
		a.verdict = signal
		if len(d.NewLearnedRule) > 0 {
			var nr struct {
				Text string `json:"text"`
			}
			if jsonUnmarshal(d.NewLearnedRule, &nr) == nil && strings.TrimSpace(nr.Text) != "" {
				if rules, err := agent.Add(a.genome.LearnedRules, agent.LearnedRule{Text: nr.Text, Confidence: 0.5}); err == nil {
					a.genome.LearnedRules = rules
				}
			}
		}
		r.bundle.Decisions = append(r.bundle.Decisions, DecisionRecord{
			Epoch: epoch, At: iso(r.now), AgentID: a.rec.ID, Model: d.ModelUsed,
			Reasoning: d.Reasoning, ActionSignal: signal, ConfigChanges: changes,
			CostUSD: round6(d.CostUSD), InputTokens: d.InputTokens, OutputTokens: d.OutputTokens,
		})
	}
}

func (r *Runner) recentLessons(n int) []string {
	if len(r.lessons) <= n {
		return append([]string(nil), r.lessons...)
	}
	return append([]string(nil), r.lessons[len(r.lessons)-n:]...)
}

// closeEpoch settles every agent's ledger, applies the lifecycle policy,
// runs reproduction, and records the epoch.
func (r *Runner) closeEpoch(ctx context.Context, e, startTick, endTick int) {
	gas := map[string]float64{}
	for _, c := range r.chains {
		for addr, v := range c.DrainCosts() {
			gas[addr] += v
		}
	}
	rec := EpochRecord{
		Epoch: e, Start: iso(r.market.Ticks[startTick].At), End: iso(r.market.Ticks[endTick].At),
		Regime: string(r.market.Ticks[endTick].Regime),
		Born:   []string{}, Died: []string{}, Paused: []string{}, LineageShare: map[string]float64{},
	}
	rent := rentPerDayUSD * r.cfg.EpochHours / 24
	var snaps []orchestrator.AgentSnapshot
	for _, a := range r.living() {
		eq := taskEquity(ctx, a.task, a.liqPnL)
		gross := eq - a.lastEquity
		a.lastEquity = eq
		infra := rent + gas[a.wallet.Address] + a.execSince
		net := gross - a.llmSinceEpoch - infra
		a.rec.GrossPnLUSD += gross
		a.rec.LLMCostUSD += a.llmSinceEpoch
		a.rec.InfraCostUSD += infra
		rec.LLMCostUSD += a.llmSinceEpoch
		a.llmSinceEpoch, a.execSince = 0, 0
		a.balance += net
		// Profit sweep: 10 % of a profitable epoch goes to the treasury
		// that funds offspring.
		if net > 0 {
			sweep := 0.10 * net
			a.balance -= sweep
			r.treasury += sweep
		}
		if a.balance > a.peakBalance {
			a.peakBalance = a.balance
		}
		a.epochNets = append(a.epochNets, net)
		if net > 0 {
			a.profitable++
			a.consecLosing = 0
		} else {
			a.losing++
			a.consecLosing++
		}
		a.rec.NetPnLUSD = a.balance - a.capital
		a.rec.Equity = append(a.rec.Equity, EquityPoint{Epoch: e, EquityUSD: round2(a.balance)})
		rec.EpochNetUSD += net
		snaps = append(snaps, r.snapshot(a))
	}

	// Lifecycle: kill and pause from the production policy.
	actions := orchestrator.DeterministicLifecyclePolicy(r.now, orchestrator.DefaultLifecyclePolicyConfig(), snaps, false)
	for _, act := range actions {
		a := r.byID[act.AgentID]
		switch act.Kind {
		case orchestrator.ActionKill:
			r.kill(ctx, e, a, act.Reason)
			rec.Died = append(rec.Died, a.rec.ID)
		case orchestrator.ActionPause:
			a.status = "paused"
			rec.Paused = append(rec.Paused, a.rec.ID)
			r.event(e, "pause", &a.rec.ID, fmt.Sprintf("%s paused: %s", a.rec.Name, humanReason(act.Reason)))
		case orchestrator.ActionResume:
			a.status = "active"
			r.event(e, "resume", &a.rec.ID, fmt.Sprintf("%s resumed", a.rec.Name))
		}
	}

	// Reproduction.
	born := r.reproduce(ctx, e)
	rec.Born = born

	// Record.
	live := r.living()
	rec.Alive = len(live)
	var genomes []agent.AgentGenome
	best, bestNet := "", math.Inf(-1)
	roots := map[string]int{}
	for _, a := range live {
		genomes = append(genomes, a.genome)
		rec.PopulationNetUSD += a.balance - a.capital
		if n := a.balance - a.capital; n > bestNet {
			best, bestNet = a.rec.ID, n
		}
		roots[r.rootOf(a)]++
	}
	for root, n := range roots {
		rec.LineageShare[root] = round4(float64(n) / float64(len(live)))
	}
	if best != "" {
		rec.BestAgentID = strPtr(best)
	}
	rec.Diversity = round4(orchestrator.DiversityScore(genomes))
	snap := r.archiveSnapshot(e)
	for _, c := range snap.Cells {
		if c.EliteID != nil {
			rec.NichesFilled++
		}
	}
	rec.PopulationNetUSD = round2(rec.PopulationNetUSD)
	rec.EpochNetUSD = round2(rec.EpochNetUSD)
	rec.LLMCostUSD = round6(rec.LLMCostUSD)
	r.bundle.Archive = append(r.bundle.Archive, snap)
	r.bundle.Epochs = append(r.bundle.Epochs, rec)
}

func (r *Runner) snapshot(a *simAgent) orchestrator.AgentSnapshot {
	window := 0.0
	for i := len(a.epochNets) - 1; i >= 0 && i >= len(a.epochNets)-5; i-- {
		window += a.epochNets[i]
	}
	dd := 0.0
	if a.peakBalance > 0 {
		dd = math.Max(0, (a.peakBalance-a.balance)/a.peakBalance)
	}
	cw, cl := r.clade(a)
	a.rec.CladeWins, a.rec.CladeLosses = cw, cl
	return orchestrator.AgentSnapshot{
		AgentID:                 a.rec.ID,
		Status:                  a.status,
		BalanceUSD:              a.balance,
		Drawdown:                dd,
		ConsecutiveLosingEpochs: a.consecLosing,
		LastHeartbeat:           r.now,
		LastStrategistVerdict:   a.verdict,
		NetProfitWindowUSD:      window,
		NodeClass:               "funded",
		ProfitableEpochs:        a.profitable,
		ChildrenCount:           len(a.rec.Children),
		LLMCostWindowUSD:        a.rec.LLMCostUSD,
		CladeProfitableEpochs:   cw,
		CladeLosingEpochs:       cl,
		LifetimeNetUSD:          a.balance - a.capital,
	}
}

// clade sums profitable and losing epochs over an agent and every
// descendant, dead ones included.
func (r *Runner) clade(a *simAgent) (int, int) {
	w, l := a.profitable, a.losing
	for _, id := range a.rec.Children {
		if c, ok := r.byID[id]; ok {
			cw, cl := r.clade(c)
			w += cw
			l += cl
		}
	}
	return w, l
}

func (r *Runner) rootOf(a *simAgent) string {
	for a.rec.ParentID != nil {
		p, ok := r.byID[*a.rec.ParentID]
		if !ok {
			break
		}
		a = p
	}
	return a.rec.ID
}

func (r *Runner) kill(ctx context.Context, e int, a *simAgent, reason string) {
	_, _ = a.task.CloseAllPositions(ctx)
	a.status = "dead"
	a.rec.Status = "dead"
	a.rec.DeathEpoch = intPtr(e)
	a.rec.CauseOfDeath = strPtr(reason)
	// The remaining balance returns to the treasury.
	if a.balance > 0 {
		r.treasury += a.balance
	}
	last := ""
	for i := len(r.bundle.Decisions) - 1; i >= 0; i-- {
		if r.bundle.Decisions[i].AgentID == a.rec.ID {
			last = r.bundle.Decisions[i].Reasoning
			break
		}
	}
	in := orchestrator.PostmortemInput{
		AgentID: a.rec.ID, Name: a.rec.Name, TaskType: a.genome.TaskType, Chain: a.genome.Chain,
		Model: a.genome.StrategistModel, Generation: a.genome.Generation, KillReason: reason,
		FinalBalanceUSD: a.balance, FinalDrawdown: 1 - a.balance/math.Max(a.peakBalance, 1e-9),
		LifetimeNetProfitUSD: a.balance - a.capital, LifetimeLLMCostUSD: a.rec.LLMCostUSD,
		EpochsLived: e - a.rec.BirthEpoch + 1, LastStrategistNote: last,
	}
	category, text, lesson := r.postmortem(ctx, in)
	a.rec.Obituary = strPtr(text)
	r.lessons = append(r.lessons, lesson)
	r.bundle.Lessons = append(r.bundle.Lessons, Lesson{Epoch: e, AgentID: a.rec.ID, Category: category, Text: lesson})
	r.event(e, "death", &a.rec.ID, fmt.Sprintf("%s died (%s) after %d epochs, net %s", a.rec.Name, humanReason(reason), in.EpochsLived, usd(in.LifetimeNetProfitUSD)))
}

// postmortem asks the orchestrator model for a diagnosis, or writes a
// rule-based one offline.
// postmortem returns the failure category, an obituary and the one-line
// lesson descendants inherit.
func (r *Runner) postmortem(ctx context.Context, in orchestrator.PostmortemInput) (category, obituary, lesson string) {
	if r.orchLLM != nil {
		res, err := orchestrator.GeneratePostmortem(ctx, r.orchLLM, in, 1024)
		if err == nil {
			r.llmCalls++
			r.llmSpend += res.CostUSD
			return string(res.Category), strings.TrimSpace(res.Summary), strings.TrimSpace(res.Diagnosis)
		}
	}
	category = "unrecoverable_loss"
	switch in.KillReason {
	case "consecutive_losing_epochs":
		category = "regime_mismatch"
	case "operating_debt_exceeded":
		category = "cost_breach"
	}
	task := strings.ReplaceAll(in.TaskType, "_", " ")
	obituary = fmt.Sprintf("[offline] %s, a generation %d %s agent on %s (%s), died of %s after %d epochs with net %s and %s of LLM spend.",
		in.Name, in.Generation, task, in.Chain, shortModel(in.Model), humanReason(in.KillReason),
		in.EpochsLived, usd(in.LifetimeNetProfitUSD), usd(in.LifetimeLLMCostUSD))
	switch category {
	case "regime_mismatch":
		lesson = fmt.Sprintf("[offline] A %s strategy on %s that keeps losing as the regime turns should cut size early rather than wait for its old market to return.", task, in.Chain)
	case "cost_breach":
		lesson = fmt.Sprintf("[offline] A %s agent on %s must earn more than its own thinking costs; slow the strategist or use a smaller model before costs outrun P&L.", task, in.Chain)
	default:
		lesson = fmt.Sprintf("[offline] A %s agent on %s needs a hard drawdown stop; it gave back %s before the swarm killed it.", task, in.Chain, usd(-in.LifetimeNetProfitUSD))
	}
	return category, obituary, lesson
}

func (r *Runner) event(epoch int, typ string, id *string, text string) {
	r.bundle.Events = append(r.bundle.Events, RunEvent{Epoch: epoch, At: iso(r.now), Type: typ, AgentID: id, Text: text})
}

// archiveSnapshot records the MAP-Elites archive: best living agent per
// (task, chain, model) niche, by trailing net profit.
func (r *Runner) archiveSnapshot(e int) ArchiveSnapshot {
	snap := ArchiveSnapshot{Epoch: e}
	best := map[string]*simAgent{}
	score := map[string]float64{}
	for _, a := range r.living() {
		k := a.rec.Niche
		s := a.balance - a.capital
		if cur, ok := best[k]; !ok || s > score[k] || (s == score[k] && a.rec.ID < cur.rec.ID) {
			best[k], score[k] = a, s
		}
	}
	for _, task := range []string{"cross_chain_yield", "liquidity_provision", "liquidation_hunting", "momentum"} {
		for _, ch := range []string{"solana", "base"} {
			for _, m := range llm.EvolvableModels() {
				cell := ArchiveCell{TaskType: task, Chain: ch, Model: m}
				if a, ok := best[task+"|"+ch+"|"+m]; ok {
					cell.EliteID = strPtr(a.rec.ID)
					cell.FitnessUSD = f64Ptr(round2(score[task+"|"+ch+"|"+m]))
				}
				snap.Cells = append(snap.Cells, cell)
			}
		}
	}
	return snap
}

func (r *Runner) finishAgents() {
	for _, a := range r.agents {
		a.rec.Status = a.status
		a.rec.NetPnLUSD = round2(a.balance - a.capital)
		a.rec.GrossPnLUSD = round2(a.rec.GrossPnLUSD)
		a.rec.LLMCostUSD = round6(a.rec.LLMCostUSD)
		a.rec.InfraCostUSD = round4(a.rec.InfraCostUSD)
		if a.closed > 0 {
			a.rec.WinRate = round4(float64(a.wins) / float64(a.closed))
		}
		a.rec.Model = a.genome.StrategistModel
		a.rec.Genome = genomeView(a.genome)
	}
}

func (r *Runner) fillMeta() {
	brainNote := "Strategists, offspring reviews and postmortems ran on the Anthropic API."
	if r.cfg.Brain == BrainOffline {
		brainNote = "No API key was set: strategist decisions come from a deterministic offline stand-in (marked [offline stand-in]) and the LLM review gates were skipped. LLM costs shown are estimates of what each call would have cost on the agent's model."
	}
	title := r.cfg.Title
	if title == "" {
		title = fmt.Sprintf("Simulated run %d: %d epochs", r.cfg.Seed, r.cfg.Epochs)
	}
	r.bundle.Run = RunMeta{
		ID:                 fmt.Sprintf("sim-%d-%s", r.cfg.Seed, r.cfg.Brain),
		Title:              title,
		CreatedAt:          iso(time.Now().UTC()),
		Mode:               "simulation",
		Seed:               r.cfg.Seed,
		EpochCount:         r.cfg.Epochs,
		EpochHours:         r.cfg.EpochHours,
		MarketSource:       "Synthetic regime-switching market (bull, bear, chop, crash, recovery) calibrated to SOL and ETH volatility; shared lending book with competing liquidators; no real chain or funds.",
		Brain:              r.cfg.Brain,
		OrchestratorModel:  r.cfg.OrchestratorModel,
		LLMSpendUSD:        round4(r.llmSpend),
		LLMCalls:           r.llmCalls,
		ParentSelector:     r.cfg.Selector,
		StartingCapitalUSD: r.cfg.StartingCapitalUSD,
		Notes: []string{
			brainNote,
			"Agents trade through the production task code; fees, slippage, gas and per-agent rent are charged to each agent's ledger.",
			fmt.Sprintf("The last %d days of market were sealed: never seen during evolution, scored once at the end.", r.cfg.HoldoutDays),
		},
	}
	r.marketSeries()
}

// marketSeries downsamples the market to hourly points for charts.
func (r *Runner) marketSeries() {
	ms := MarketSeries{Points: []MarketPoint{}}
	step := int(time.Hour / r.market.Step)
	ticksPerEpoch := int(r.cfg.EpochHours * float64(time.Hour) / float64(r.market.Step))
	for i := 0; i < len(r.market.Ticks); i += step {
		t := r.market.Ticks[i]
		ms.Points = append(ms.Points, MarketPoint{
			T: iso(t.At), SOL: round2(t.SOL), ETH: round2(t.ETH), Epoch: i/ticksPerEpoch + 1,
		})
	}
	for _, s := range r.market.Regimes {
		ms.Regimes = append(ms.Regimes, RegimeBand{Start: iso(s.Start), End: iso(s.End), Label: string(s.Regime)})
	}
	if r.evoTicks < len(r.market.Ticks) {
		ms.HoldoutStartsAt = iso(r.market.Ticks[r.evoTicks].At)
	}
	r.bundle.Market = ms
}

func genomeView(g agent.AgentGenome) GenomeView {
	rules := []LearnedRuleView{}
	for _, lr := range g.LearnedRules {
		rules = append(rules, LearnedRuleView{ID: lr.ID, Text: lr.Text, Confidence: round4(lr.Confidence)})
	}
	cfg := map[string]interface{}{}
	for k, v := range g.StrategyConfig {
		cfg[k] = v
	}
	return GenomeView{
		StrategistPrompt:          g.StrategistPrompt,
		StrategyConfig:            cfg,
		BanditPolicies:            append([]string{}, g.BanditPolicies...),
		LearnedRules:              rules,
		StrategistIntervalSeconds: g.StrategistIntervalSeconds,
	}
}

// diffGenomes lists what changed from parent to child.
func diffGenomes(p, c agent.AgentGenome) []DiffEntry {
	out := []DiffEntry{}
	add := func(path string, from, to interface{}) {
		out = append(out, DiffEntry{Path: path, From: from, To: to})
	}
	if p.TaskType != c.TaskType {
		add("task_type", p.TaskType, c.TaskType)
	}
	if p.Chain != c.Chain {
		add("chain", p.Chain, c.Chain)
	}
	if p.StrategistModel != c.StrategistModel {
		add("strategist_model", p.StrategistModel, c.StrategistModel)
	}
	if p.StrategistIntervalSeconds != c.StrategistIntervalSeconds {
		add("strategist_interval_seconds", p.StrategistIntervalSeconds, c.StrategistIntervalSeconds)
	}
	if stripMarkers(p.StrategistPrompt) != stripMarkers(c.StrategistPrompt) {
		add("strategist_prompt", stripMarkers(p.StrategistPrompt), stripMarkers(c.StrategistPrompt))
	}
	keys := map[string]bool{}
	for k := range p.StrategyConfig {
		keys[k] = true
	}
	for k := range c.StrategyConfig {
		keys[k] = true
	}
	var sorted []string
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		a, b := p.StrategyConfig[k], c.StrategyConfig[k]
		if fmt.Sprint(a) != fmt.Sprint(b) {
			add("strategy_config."+k, a, b)
		}
	}
	if strings.Join(p.BanditPolicies, ",") != strings.Join(c.BanditPolicies, ",") {
		add("bandit_policies", p.BanditPolicies, c.BanditPolicies)
	}
	return out
}

// stripMarkers drops the "// mut-vN" lines Mutate appends to a prompt,
// which are bookkeeping, not strategy.
func stripMarkers(s string) string {
	var keep []string
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "// mut-v") {
			continue
		}
		keep = append(keep, line)
	}
	return strings.TrimSpace(strings.Join(keep, "\n"))
}
