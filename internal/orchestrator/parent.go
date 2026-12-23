package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/veermshah/cambrian/internal/agent"
	"github.com/veermshah/cambrian/internal/llm"
)

// EpochState carries every collection of data RunEpoch needs to do its
// job. The parent orchestrator builds it from db.Queries once per
// epoch; pure-function epoch logic operates on this snapshot.
type EpochState struct {
	EpochID   string
	StartedAt time.Time
	Snapshots []AgentSnapshot
	// Genomes maps agent_id → genome for quality check / crossover /
	// postmortem context. Built from the same query that produced
	// Snapshots.
	Genomes map[string]agent.AgentGenome
	// SwarmGenomes is the flat list — same data, but ordered for the
	// diversity score and adversarial review consumers.
	SwarmGenomes []agent.AgentGenome
	// CarriedDebt per agent at epoch start, for Settle.
	CarriedDebt map[string]float64
	// BudgetTight is set by BudgetTracker.State() == Tight.
	BudgetTight bool
	// OffspringProposals is the queue of candidates to evaluate this
	// epoch. Built by chunk 21's reproduction-eligibility query.
	OffspringProposals []OffspringProposal
	// DeadAgents is the list of agent IDs killed earlier this epoch
	// (by the lifecycle policy step) whose postmortems still need
	// running. The orchestrator appends to this as kills happen.
	DeadAgents []PostmortemInput
	// Births counts children materialized so far this epoch.
	Births int
}

// OffspringProposal is one candidate to consider spawning this epoch.
// Built from healthy parent agents whose ReproductionPolicy allows it.
type OffspringProposal struct {
	ProposalID string
	ParentID   string
	// Candidate is the post-Mutate (and optionally post-Crossover)
	// genome. The parent orchestrator runs Mutate before queuing the
	// proposal.
	Candidate agent.AgentGenome
	// ReproductionReserveUSD must cover the candidate's seed capital +
	// API reserve + failure buffer. Solvency check rejects when the
	// parent doesn't have it.
	ReproductionReserveUSD float64
	// ParentLedger is the parent's latest Ledger row, used by the
	// solvency check.
	ParentLedger Ledger
	// ParentCarriedDebt is the parent's outstanding debt at proposal
	// time. Solvency check rejects when > 0.
	ParentCarriedDebt float64

	// Provenance written by ProposeOffspring and persisted to
	// offspring_proposals.rationale + lineage on materialization.
	EpochID         string
	EvolutionMethod string // EvolutionMutation | EvolutionCrossover
	SecondParentID  string // set for crossover
	Inheritance     *CrossoverInheritance
	Rationale       string
}

// OffspringDecision is the per-proposal outcome the pipeline writes to
// the `offspring_proposals` table.
type OffspringDecision struct {
	ProposalID  string
	ParentID    string
	Outcome     OffspringOutcome
	RejectTag   string  // e.g. "insolvent", "quality_reject", "adversarial_reject", "backtest_failed"
	CostUSD     float64 // sum of quality + adversarial + backtest costs
	Quality     *QualityResult
	Adversarial *AdversarialResult
	// Method is EvolutionMutation or EvolutionCrossover.
	Method string
	// ChildID is the materialized agent's UUID; set only when the
	// proposal was approved and a Materializer was configured.
	ChildID string
}

// OffspringOutcome is the closed set of states an offspring proposal
// can land in.
type OffspringOutcome string

const (
	OffspringApproved     OffspringOutcome = "approved"
	OffspringRejected     OffspringOutcome = "rejected"
	OffspringRevise       OffspringOutcome = "revise"
	OffspringMaterialized OffspringOutcome = "materialized"
)

// EpochResult is what RunEpoch returns. The parent orchestrator
// persists each field to the corresponding DB table.
type EpochResult struct {
	EpochID            string
	Ledgers            []Ledger
	Sweeps             []SweepDecision
	LifecycleActions   []LifecycleAction
	OffspringDecisions []OffspringDecision
	// Proposals are the new candidates queued this epoch for evaluation
	// next epoch (ProposeOffspring output).
	Proposals   []OffspringProposal
	Postmortems []PostmortemResult
	// Promoted lists shadow agents that earned the right to breed.
	Promoted       []string
	BreakerTripped bool
	BreakerReason  string
	EndedAt        time.Time
}

// EpochStore is the narrow DB surface RunEpoch needs. The parent
// orchestrator wires *db.Queries to it.
type EpochStore interface {
	LoadEpochState(ctx context.Context, epochID string) (EpochState, error)
	PersistLedger(ctx context.Context, l Ledger) error
	PersistSweep(ctx context.Context, d SweepDecision) error
	PersistOffspringDecision(ctx context.Context, d OffspringDecision) error
	PersistPostmortem(ctx context.Context, p PostmortemResult, agentID string) error
	LogEpoch(ctx context.Context, r EpochResult) error
}

// ProposalEnqueuer is the optional store surface that persists newly
// generated proposals as `pending` rows for the next epoch to judge.
// PostgresEpochStore implements it; RunEpoch type-asserts on Store.
type ProposalEnqueuer interface {
	EnqueueOffspringProposal(ctx context.Context, p OffspringProposal) error
}

// OffspringMaterializer turns an approved proposal into a live agent:
// wallet, agents row, lineage row, lifecycle:spawn event. Returns the
// child agent's UUID. runtime.OffspringSpawner is the production
// binding; nil ⇒ approved proposals stay `approved` until an operator
// materializes them.
type OffspringMaterializer interface {
	Materialize(ctx context.Context, p OffspringProposal) (childID string, err error)
}

// LifecycleExecutor is the runtime side that actually performs kills /
// pauses / resumes. In production this is runtime.LifecycleManager;
// tests inject a fake that records calls.
type LifecycleExecutor interface {
	Kill(ctx context.Context, agentID, reason string) error
	Pause(ctx context.Context, agentID, reason string) error
	Resume(ctx context.Context, agentID, reason string) error
}

// BreakerControl is the parent orchestrator's view of the circuit
// breaker. Defined here (rather than imported from runtime) so this
// package doesn't depend on runtime — the parent orchestrator's main()
// glue code wires runtime.CircuitBreaker into this interface.
type BreakerControl interface {
	Halted() bool
	EvaluateEpoch(outcome EpochBreakerOutcome) string
}

// EpochBreakerOutcome mirrors runtime.EpochOutcome but lives in this
// package so the interface above doesn't pull in runtime.
type EpochBreakerOutcome struct {
	FundedNodes      int
	NodesHitStopLoss int
	RPCRequests      int
	RPCErrors        int
	WindowDuration   time.Duration
}

// EventBus is the narrow Redis publish surface RunEpoch needs to emit
// `events:epoch_completed`. Chunk 28 will consume these for Telegram.
type EventBus interface {
	Publish(ctx context.Context, channel string, payload []byte) error
}

// BacktestRunner is the chunk-25 surface, stubbed here. Returns true
// when the candidate passes the historical backtest. nil ⇒ skip
// backtesting (default for devnet).
type BacktestRunner interface {
	Run(ctx context.Context, candidate agent.AgentGenome) (passed bool, err error)
}

// RootOrchestratorConfig packages every dependency RunEpoch needs.
// Built once at process start; immutable afterwards.
type RootOrchestratorConfig struct {
	Store     EpochStore
	Lifecycle LifecycleExecutor
	Breaker   BreakerControl
	Bus       EventBus
	// LLM powers the quality check, the adversarial review and the written
	// postmortems. nil runs evolution without them: selection, breeding
	// and death are arithmetic, the two reviews are skipped, and
	// postmortems come from RulePostmortem.
	LLM                llm.LLMClient
	Backtest           BacktestRunner        // optional
	Materializer       OffspringMaterializer // optional
	Reproduction       ReproductionConfig    // zero ⇒ DefaultReproductionConfig
	LifecyclePolicyCfg LifecyclePolicyConfig
	Clock              func() time.Time
	RNG                func() *rand.Rand
	MaxLLMTokens       int
	// MaxPopulation caps the living. At the cap, an approved child takes
	// the place of the weakest mature agent instead of being turned away,
	// so evolution keeps moving. Zero means no cap.
	MaxPopulation int
	// PromoteAfterEpochs lets a shadow agent breed once it has this many
	// profitable epochs and is up over its life. Zero disables promotion.
	PromoteAfterEpochs int
}

// RootOrchestrator is the per-process singleton that runs one epoch at
// a time. Not safe to call RunEpoch concurrently against itself — that
// would conflict on the underlying DB rows.
type RootOrchestrator struct {
	cfg RootOrchestratorConfig
}

// NewRootOrchestrator validates the config and returns an orchestrator
// ready to run.
func NewRootOrchestrator(cfg RootOrchestratorConfig) (*RootOrchestrator, error) {
	if cfg.Store == nil {
		return nil, errors.New("root: store required")
	}
	if cfg.Lifecycle == nil {
		return nil, errors.New("root: lifecycle executor required")
	}
	if cfg.Breaker == nil {
		return nil, errors.New("root: breaker required")
	}
	if cfg.Bus == nil {
		return nil, errors.New("root: event bus required")
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.RNG == nil {
		cfg.RNG = func() *rand.Rand { return rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0)) }
	}
	if cfg.MaxLLMTokens <= 0 {
		cfg.MaxLLMTokens = 1024
	}
	if cfg.Reproduction.MaxProposalsPerEpoch <= 0 {
		cfg.Reproduction = DefaultReproductionConfig()
	}
	return &RootOrchestrator{cfg: cfg}, nil
}

// RunEpoch executes the full per-epoch flow from spec line 487:
//
//  0. settle every agent's books (EpochSettler, when the store has it)
//  1. gather state              (cfg.Store.LoadEpochState)
//  2. deterministic kill/pause  (DeterministicLifecyclePolicy)
//  3. execute lifecycle actions (cfg.Lifecycle)
//  4. process offspring         (solvency → quality → adversarial → backtest → materialize)
//  5. propose next offspring    (ProposeOffspring — archive-sampled parents, mutation/crossover)
//  6. postmortem each killed    (GeneratePostmortem)
//  7. evaluate breaker triggers (cfg.Breaker.EvaluateEpoch)
//  8. log epoch + emit event    (cfg.Store.LogEpoch + cfg.Bus.Publish)
//
// Settlement comes first, so by the time the policy sees the snapshots
// each agent's ledger is final.
//
// Returns an EpochResult summarizing every action taken. The result is
// also persisted via LogEpoch before return.
func (r *RootOrchestrator) RunEpoch(ctx context.Context, epochID string) (EpochResult, error) {
	startedAt := r.cfg.Clock()
	result := EpochResult{EpochID: epochID}
	if settler, ok := r.cfg.Store.(EpochSettler); ok {
		ledgers, err := settler.SettleEpoch(ctx, epochID, startedAt)
		if err != nil {
			return EpochResult{}, fmt.Errorf("run epoch %s: settle: %w", epochID, err)
		}
		result.Ledgers = ledgers
	}
	state, err := r.cfg.Store.LoadEpochState(ctx, epochID)
	if err != nil {
		return EpochResult{}, fmt.Errorf("run epoch %s: load state: %w", epochID, err)
	}

	// Step: deterministic lifecycle policy. Synchronous so postmortems
	// below see the freshly-killed agents.
	actions := DeterministicLifecyclePolicy(startedAt, r.cfg.LifecyclePolicyCfg, state.Snapshots, state.BudgetTight)
	result.LifecycleActions = actions
	for _, action := range actions {
		if err := r.executeAction(ctx, action); err != nil {
			// Log + continue — one failed lifecycle action shouldn't
			// stop the epoch. The parent orchestrator decides whether
			// to alert.
			continue
		}
		if action.Kind == ActionKill {
			markDead(state.Snapshots, action.AgentID)
			if pm, ok := r.postmortemInputFor(state, action); ok {
				state.DeadAgents = append(state.DeadAgents, pm)
			}
		}
	}

	// Step: let shadow agents that have proved themselves breed.
	result.Promoted = r.promote(ctx, &state)

	// Step: offspring proposals. Each proposal runs through the gates
	// in order and rejects on the first failure.
	for _, prop := range state.OffspringProposals {
		decision := r.processOffspring(ctx, state, prop)
		if decision.Outcome == OffspringApproved && !r.makeRoom(ctx, &state, &result, prop.ParentID) {
			decision.Outcome = OffspringRejected
			decision.RejectTag = "no_room"
		}
		if decision.Outcome == OffspringApproved && r.cfg.Materializer != nil {
			if childID, err := r.cfg.Materializer.Materialize(ctx, prop); err == nil {
				decision.ChildID = childID
				decision.Outcome = OffspringMaterialized
				state.Births++
			}
		}
		result.OffspringDecisions = append(result.OffspringDecisions, decision)
		_ = r.cfg.Store.PersistOffspringDecision(ctx, decision)
	}

	// Step: queue next epoch's candidates. Judged next epoch so the LLM
	// gates above see a settled ledger for the parent.
	if !r.cfg.Breaker.Halted() {
		result.Proposals = ProposeOffspring(r.cfg.RNG(), r.cfg.Reproduction, state)
		if enq, ok := r.cfg.Store.(ProposalEnqueuer); ok {
			for _, p := range result.Proposals {
				_ = enq.EnqueueOffspringProposal(ctx, p)
			}
		}
	}

	// Step: postmortems for agents killed this epoch.
	for _, in := range state.DeadAgents {
		pm, err := GeneratePostmortem(ctx, r.cfg.LLM, in, r.cfg.MaxLLMTokens)
		if err != nil {
			// No model, or the call failed: a death still gets a record.
			pm = RulePostmortem(in)
		}
		_ = r.cfg.Store.PersistPostmortem(ctx, pm, in.AgentID)
		result.Postmortems = append(result.Postmortems, pm)
	}

	// Step: evaluate circuit breaker.
	reason := r.cfg.Breaker.EvaluateEpoch(r.breakerOutcome(state, actions))
	if reason != "" {
		result.BreakerTripped = true
		result.BreakerReason = reason
	}

	result.EndedAt = r.cfg.Clock()
	if err := r.cfg.Store.LogEpoch(ctx, result); err != nil {
		return result, fmt.Errorf("run epoch %s: log: %w", epochID, err)
	}
	_ = r.cfg.Bus.Publish(ctx, "events:epoch_completed", []byte(epochID))
	return result, nil
}

// promoter is the optional executor surface for shadow → funded.
// runtime.LifecycleManager has it.
type promoter interface {
	Promote(ctx context.Context, agentID, reason string) error
}

func (r *RootOrchestrator) promote(ctx context.Context, state *EpochState) []string {
	p, ok := r.cfg.Lifecycle.(promoter)
	if !ok || r.cfg.PromoteAfterEpochs <= 0 {
		return nil
	}
	var out []string
	for i := range state.Snapshots {
		s := &state.Snapshots[i]
		if s.Status != "active" || s.NodeClass != "shadow" ||
			s.ProfitableEpochs < r.cfg.PromoteAfterEpochs || s.LifetimeNetUSD <= 0 {
			continue
		}
		if err := p.Promote(ctx, s.AgentID, "sustained_profit"); err != nil {
			continue
		}
		s.NodeClass = "funded"
		out = append(out, s.AgentID)
	}
	return out
}

// matureEpochs is how long an agent is safe from being displaced: long
// enough to judge it on more than its opening costs.
const matureEpochs = 5

// makeRoom reports whether one more agent fits. At the cap it kills the
// mature agent with the lowest lifetime profit, never the child's parent,
// with reason "outcompeted".
func (r *RootOrchestrator) makeRoom(ctx context.Context, state *EpochState, result *EpochResult, parentID string) bool {
	if r.cfg.MaxPopulation <= 0 {
		return true
	}
	living, weakest := state.Births, -1
	for i, s := range state.Snapshots {
		if s.Status == "dead" {
			continue
		}
		living++
		if s.AgentID == parentID || s.EpochsLived < matureEpochs {
			continue
		}
		if weakest < 0 || s.LifetimeNetUSD < state.Snapshots[weakest].LifetimeNetUSD {
			weakest = i
		}
	}
	if living < r.cfg.MaxPopulation {
		return true
	}
	if weakest < 0 {
		return false
	}
	action := LifecycleAction{AgentID: state.Snapshots[weakest].AgentID, Kind: ActionKill, Reason: "outcompeted"}
	if err := r.executeAction(ctx, action); err != nil {
		return false
	}
	state.Snapshots[weakest].Status = "dead"
	result.LifecycleActions = append(result.LifecycleActions, action)
	if pm, ok := r.postmortemInputFor(*state, action); ok {
		state.DeadAgents = append(state.DeadAgents, pm)
	}
	return true
}

func (r *RootOrchestrator) executeAction(ctx context.Context, a LifecycleAction) error {
	switch a.Kind {
	case ActionKill:
		return r.cfg.Lifecycle.Kill(ctx, a.AgentID, a.Reason)
	case ActionPause:
		return r.cfg.Lifecycle.Pause(ctx, a.AgentID, a.Reason)
	case ActionResume:
		return r.cfg.Lifecycle.Resume(ctx, a.AgentID, a.Reason)
	default:
		return fmt.Errorf("unknown lifecycle action: %s", a.Kind)
	}
}

// processOffspring runs one proposal through the gates. Spec order:
// solvency → quality check → adversarial review → backtest. Reject on
// first failure with a structured tag so the dashboard can group
// rejections by failure mode.
func (r *RootOrchestrator) processOffspring(ctx context.Context, state EpochState, prop OffspringProposal) OffspringDecision {
	decision := OffspringDecision{ProposalID: prop.ProposalID, ParentID: prop.ParentID, Method: prop.EvolutionMethod}

	// Gate 1: solvency. Parent must have positive net profit, no
	// outstanding debt, and enough reproduction reserve.
	if prop.ParentLedger.RealizedNetProfit <= 0 || prop.ParentCarriedDebt > 0 ||
		prop.ParentLedger.RealizedNetProfit < prop.ReproductionReserveUSD {
		decision.Outcome = OffspringRejected
		decision.RejectTag = "insolvent"
		return decision
	}

	// Gate 2: quality check.
	swarmCtx := SwarmContext{
		DiversityScore:  DiversityScore(state.SwarmGenomes),
		ExistingGenomes: summarizeSwarm(state.SwarmGenomes),
	}
	q, err := QualityCheck(ctx, r.cfg.LLM, prop.Candidate, swarmCtx, r.cfg.MaxLLMTokens)
	if err == nil {
		decision.Quality = &q
		decision.CostUSD += q.CostUSD
		if q.Verdict == VerdictReject {
			decision.Outcome = OffspringRejected
			decision.RejectTag = "quality_reject"
			return decision
		}
	}

	// Gate 3: adversarial review.
	a, err := AdversarialReview(ctx, r.cfg.LLM, prop.Candidate, swarmCtx, r.cfg.MaxLLMTokens)
	if err == nil {
		decision.Adversarial = &a
		decision.CostUSD += a.CostUSD
		if a.Verdict == AdversarialReject {
			decision.Outcome = OffspringRejected
			decision.RejectTag = "adversarial_reject"
			return decision
		}
	}

	// Gate 4: optional backtest stub. Chunk 25 lands the real one.
	if r.cfg.Backtest != nil {
		passed, err := r.cfg.Backtest.Run(ctx, prop.Candidate)
		if err != nil || !passed {
			decision.Outcome = OffspringRejected
			decision.RejectTag = "backtest_failed"
			return decision
		}
	}

	switch {
	case decision.Quality != nil && decision.Quality.Verdict == VerdictRevise,
		decision.Adversarial != nil && decision.Adversarial.Verdict == AdversarialRevise:
		decision.Outcome = OffspringRevise
	default:
		decision.Outcome = OffspringApproved
	}
	return decision
}

// markDead keeps this epoch's kills out of parent selection.
func markDead(snaps []AgentSnapshot, id string) {
	for i := range snaps {
		if snaps[i].AgentID == id {
			snaps[i].Status = "dead"
			return
		}
	}
}

func (r *RootOrchestrator) postmortemInputFor(state EpochState, action LifecycleAction) (PostmortemInput, bool) {
	g, ok := state.Genomes[action.AgentID]
	if !ok {
		return PostmortemInput{}, false
	}
	var snap AgentSnapshot
	for _, s := range state.Snapshots {
		if s.AgentID == action.AgentID {
			snap = s
			break
		}
	}
	return PostmortemInput{
		AgentID:              action.AgentID,
		Name:                 g.Name,
		TaskType:             g.TaskType,
		Chain:                g.Chain,
		Model:                g.StrategistModel,
		Generation:           g.Generation,
		KillReason:           action.Reason,
		FinalBalanceUSD:      snap.BalanceUSD,
		FinalDrawdown:        snap.Drawdown,
		LifetimeNetProfitUSD: lifetimeNet(snap),
		LifetimeLLMCostUSD:   snap.LLMCostLifetimeUSD,
		EpochsLived:          snap.EpochsLived,
		LastStrategistNote:   snap.LastStrategistVerdict,
	}, true
}

// lifetimeNet falls back to the window for stores that do not track
// lifetime profit.
func lifetimeNet(s AgentSnapshot) float64 {
	if s.LifetimeNetUSD != 0 {
		return s.LifetimeNetUSD
	}
	return s.NetProfitWindowUSD
}

func (r *RootOrchestrator) breakerOutcome(state EpochState, actions []LifecycleAction) EpochBreakerOutcome {
	out := EpochBreakerOutcome{WindowDuration: 5 * time.Minute}
	for _, s := range state.Snapshots {
		if s.NodeClass == "funded" {
			out.FundedNodes++
		}
	}
	for _, a := range actions {
		if a.Kind == ActionKill && a.Reason == "max_drawdown_exceeded" {
			out.NodesHitStopLoss++
		}
	}
	return out
}

func summarizeSwarm(swarm []agent.AgentGenome) []GenomeSummary {
	out := make([]GenomeSummary, 0, len(swarm))
	for _, g := range swarm {
		out = append(out, GenomeSummary{
			Name:       g.Name,
			TaskType:   g.TaskType,
			Chain:      g.Chain,
			Model:      g.StrategistModel,
			Generation: g.Generation,
		})
	}
	return out
}
