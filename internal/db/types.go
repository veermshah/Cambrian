package db

import "encoding/json"

// Agent mirrors the agents table closely enough for inserts. JSON columns
// are passed as raw json.RawMessage so the caller (e.g. cmd/init-treasury)
// owns serialization — keeps internal/db from importing the genome package.
type Agent struct {
	ID                        string
	ParentID                  string // empty ⇒ NULL (seed / treasury nodes)
	Name                      string
	Chain                     string
	WalletAddress             string
	WalletKeyEncrypted        []byte
	TaskType                  string
	StrategyConfig            json.RawMessage
	StrategistPrompt          string
	StrategistModel           string
	StrategistIntervalSeconds int
	BanditPolicies            json.RawMessage
	LearnedRules              json.RawMessage
	SleepSchedule             json.RawMessage
	ReproductionPolicy        json.RawMessage
	CostPolicy                json.RawMessage
	CommunicationPolicy       json.RawMessage
	NodeClass                 string
	Generation                int
	LineageDepth              int
	CapitalAllocated          float64
	// TaskState is the task's saved positions and cash (see
	// tasks.Persistent); empty until the agent first runs.
	TaskState json.RawMessage
}

// Trade represents a row in the trades table. Mirrors the schema in
// migrations/0001_init.up.sql; chunk 14's NodeRunner produces these
// from the Task layer's chain-agnostic trades and hands them straight
// to LogTrade.
type Trade struct {
	AgentID          string
	EpochID          string // empty string ⇒ NULL
	Chain            string
	TradeType        string
	TokenPair        string
	DEX              string
	AmountIn         float64
	AmountOut        float64
	FeePaid          float64
	PnL              float64 // 0 ⇒ NULL (we never insert literal 0 PnL because the schema allows NULL)
	TxSignature      string  // empty ⇒ NULL
	IsPaperTrade     bool
	BanditPolicyUsed string
	Metadata         json.RawMessage
}

// StrategistDecision represents a row in strategist_decisions. Inserted
// by the strategist after every LLM call — including malformed
// responses, where output_raw still carries the raw model text so the
// operator can diagnose drift offline.
type StrategistDecision struct {
	AgentID                    string
	InputSummary               json.RawMessage
	OutputRaw                  string
	ConfigChanges              json.RawMessage // optional
	Reasoning                  string
	IntelBroadcasts            json.RawMessage // optional
	OffspringProposalSubmitted bool
	NewLearnedRule             json.RawMessage // optional
	ModelUsed                  string
	InputTokens                int
	OutputTokens               int
	CostUSD                    float64
}

// Lineage represents a row in lineage: how a child agent was derived.
// EvolutionMethod is "mutation" or "crossover"; SecondParentID is set
// only for crossover. MutationsApplied is free-form JSON provenance
// (module inheritance, mutation markers).
type Lineage struct {
	ChildID          string
	ParentID         string
	SecondParentID   string // empty ⇒ NULL
	EvolutionMethod  string
	MutationsApplied json.RawMessage
	SpawnReasoning   string
}

// Epoch represents a row in epochs.
type Epoch struct{}

// OffspringProposal represents a row in offspring_proposals.
type OffspringProposal struct{}

// Postmortem represents a row in postmortems.
type Postmortem struct{}

// LedgerRow represents a row in agent_ledgers.
type LedgerRow struct{}
