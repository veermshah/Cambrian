package sim

// Bundle is the JSON document cmd/sim writes and the showcase site
// renders. It mirrors site/lib/run-bundle.ts; keep the two in step.
type Bundle struct {
	SchemaVersion int               `json:"schema_version"`
	Run           RunMeta           `json:"run"`
	Market        MarketSeries      `json:"market"`
	Agents        []*AgentRecord    `json:"agents"`
	Epochs        []EpochRecord     `json:"epochs"`
	Events        []RunEvent        `json:"events"`
	Decisions     []DecisionRecord  `json:"decisions"`
	Proposals     []ProposalRecord  `json:"proposals"`
	Lessons       []Lesson          `json:"lessons"`
	Archive       []ArchiveSnapshot `json:"archive"`
	Holdout       HoldoutResult     `json:"holdout"`
}

type RunMeta struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	CreatedAt          string   `json:"created_at"`
	Mode               string   `json:"mode"`
	Seed               uint64   `json:"seed"`
	EpochCount         int      `json:"epoch_count"`
	EpochHours         float64  `json:"epoch_hours"`
	MarketSource       string   `json:"market_source"`
	Brain              string   `json:"brain"`
	OrchestratorModel  string   `json:"orchestrator_model"`
	LLMSpendUSD        float64  `json:"llm_spend_usd"`
	LLMCalls           int      `json:"llm_calls"`
	ParentSelector     string   `json:"parent_selector"`
	StartingCapitalUSD float64  `json:"starting_capital_usd"`
	Notes              []string `json:"notes"`
}

type RegimeBand struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Label string `json:"label"`
}

type MarketPoint struct {
	T     string  `json:"t"`
	SOL   float64 `json:"sol"`
	ETH   float64 `json:"eth"`
	Epoch int     `json:"epoch"`
}

type MarketSeries struct {
	Regimes         []RegimeBand  `json:"regimes"`
	Points          []MarketPoint `json:"points"`
	HoldoutStartsAt string        `json:"holdout_starts_at"`
}

type LearnedRuleView struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
}

type GenomeView struct {
	StrategistPrompt          string                 `json:"strategist_prompt"`
	StrategyConfig            map[string]interface{} `json:"strategy_config"`
	BanditPolicies            []string               `json:"bandit_policies"`
	LearnedRules              []LearnedRuleView      `json:"learned_rules"`
	StrategistIntervalSeconds int                    `json:"strategist_interval_seconds"`
}

type DiffEntry struct {
	Path string      `json:"path"`
	From interface{} `json:"from"`
	To   interface{} `json:"to"`
}

type EquityPoint struct {
	Epoch     int     `json:"epoch"`
	EquityUSD float64 `json:"equity_usd"`
}

type AgentRecord struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	ParentID        *string       `json:"parent_id"`
	SecondParentID  *string       `json:"second_parent_id"`
	Origin          string        `json:"origin"`
	Generation      int           `json:"generation"`
	BirthEpoch      int           `json:"birth_epoch"`
	DeathEpoch      *int          `json:"death_epoch"`
	Status          string        `json:"status"`
	CauseOfDeath    *string       `json:"cause_of_death"`
	TaskType        string        `json:"task_type"`
	Chain           string        `json:"chain"`
	Model           string        `json:"model"`
	Niche           string        `json:"niche"`
	Genome          GenomeView    `json:"genome"`
	GenomeDiff      []DiffEntry   `json:"genome_diff"`
	MutationSummary *string       `json:"mutation_summary"`
	CapitalUSD      float64       `json:"capital_usd"`
	GrossPnLUSD     float64       `json:"gross_pnl_usd"`
	LLMCostUSD      float64       `json:"llm_cost_usd"`
	InfraCostUSD    float64       `json:"infra_cost_usd"`
	NetPnLUSD       float64       `json:"net_pnl_usd"`
	TradeCount      int           `json:"trade_count"`
	WinRate         float64       `json:"win_rate"`
	Equity          []EquityPoint `json:"equity"`
	Children        []string      `json:"children"`
	CladeWins       int           `json:"clade_wins"`
	CladeLosses     int           `json:"clade_losses"`
	Obituary        *string       `json:"obituary"`
}

type EpochRecord struct {
	Epoch            int                `json:"epoch"`
	Start            string             `json:"start"`
	End              string             `json:"end"`
	Regime           string             `json:"regime"`
	Alive            int                `json:"alive"`
	Born             []string           `json:"born"`
	Died             []string           `json:"died"`
	Paused           []string           `json:"paused"`
	PopulationNetUSD float64            `json:"population_net_usd"`
	EpochNetUSD      float64            `json:"epoch_net_usd"`
	LLMCostUSD       float64            `json:"llm_cost_usd"`
	BestAgentID      *string            `json:"best_agent_id"`
	Diversity        float64            `json:"diversity"`
	NichesFilled     int                `json:"niches_filled"`
	LineageShare     map[string]float64 `json:"lineage_share"`
}

type RunEvent struct {
	Epoch   int     `json:"epoch"`
	At      string  `json:"at"`
	Type    string  `json:"type"`
	AgentID *string `json:"agent_id"`
	Text    string  `json:"text"`
}

type DecisionRecord struct {
	Epoch         int                    `json:"epoch"`
	At            string                 `json:"at"`
	AgentID       string                 `json:"agent_id"`
	Model         string                 `json:"model"`
	Reasoning     string                 `json:"reasoning"`
	ActionSignal  string                 `json:"action_signal"`
	ConfigChanges map[string]interface{} `json:"config_changes"`
	CostUSD       float64                `json:"cost_usd"`
	InputTokens   int                    `json:"input_tokens"`
	OutputTokens  int                    `json:"output_tokens"`
}

type BacktestView struct {
	PnLUSD       float64 `json:"pnl_usd"`
	ParentPnLUSD float64 `json:"parent_pnl_usd"`
	ZScore       float64 `json:"z_score"`
	Trades       int     `json:"trades"`
}

type ProposalRecord struct {
	ID             string        `json:"id"`
	Epoch          int           `json:"epoch"`
	ParentID       string        `json:"parent_id"`
	SecondParentID *string       `json:"second_parent_id"`
	Method         string        `json:"method"`
	ChildID        *string       `json:"child_id"`
	Verdict        string        `json:"verdict"`
	RejectedAt     *string       `json:"rejected_at"`
	Rationale      string        `json:"rationale"`
	QualityNote    *string       `json:"quality_note"`
	BullCase       *string       `json:"bull_case"`
	BearCase       *string       `json:"bear_case"`
	Synthesis      *string       `json:"synthesis"`
	Backtest       *BacktestView `json:"backtest"`
}

type Lesson struct {
	Epoch    int    `json:"epoch"`
	AgentID  string `json:"agent_id"`
	Category string `json:"category"`
	Text     string `json:"text"`
}

type ArchiveCell struct {
	TaskType   string   `json:"task_type"`
	Chain      string   `json:"chain"`
	Model      string   `json:"model"`
	EliteID    *string  `json:"elite_id"`
	FitnessUSD *float64 `json:"fitness_usd"`
}

type ArchiveSnapshot struct {
	Epoch int           `json:"epoch"`
	Cells []ArchiveCell `json:"cells"`
}

type HoldoutEntry struct {
	AgentID   string  `json:"agent_id"`
	NetPnLUSD float64 `json:"net_pnl_usd"`
	Trades    int     `json:"trades"`
}

type HoldoutResult struct {
	Start          string         `json:"start"`
	End            string         `json:"end"`
	Evolved        []HoldoutEntry `json:"evolved"`
	Seeds          []HoldoutEntry `json:"seeds"`
	EvolvedMeanUSD float64        `json:"evolved_mean_usd"`
	SeedsMeanUSD   float64        `json:"seeds_mean_usd"`
	BuyAndHoldUSD  float64        `json:"buy_and_hold_usd"`
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }
func f64Ptr(f float64) *float64 {
	return &f
}
