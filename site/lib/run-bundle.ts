// Run bundle: the JSON file `go run ./cmd/sim` writes and the showcase
// site renders. One bundle = one complete evolutionary run. The Go side
// is internal/sim/bundle.go; keep the two in step.
//
// Money is USD. Times are ISO-8601 UTC. Epoch numbers start at 1.

export interface RunBundle {
  schema_version: 1;
  run: RunMeta;
  /** Market the run traded on, downsampled for charts. */
  market: MarketSeries;
  agents: AgentRecord[];
  epochs: EpochRecord[];
  /** Births, deaths, pauses, rejections, crossovers, notable trades. */
  events: RunEvent[];
  /** Strategist calls: what each agent's LLM saw and decided. */
  decisions: StrategistDecision[];
  /** Every offspring proposal and how it fared in the gates. */
  proposals: OffspringProposal[];
  /** Lessons distilled from dead agents, shared with the living. */
  lessons: Lesson[];
  /** MAP-Elites archive after each epoch. */
  archive: ArchiveSnapshot[];
  /** Sealed held-out evaluation, scored once after evolution ends. */
  holdout: HoldoutResult;
}

export interface RunMeta {
  id: string;
  title: string;
  created_at: string;
  /** "simulation" = synthetic or replayed market, no chain; "devnet" = live testnet run. */
  mode: "simulation" | "devnet";
  seed: number;
  epoch_count: number;
  /** Simulated hours per epoch. */
  epoch_hours: number;
  market_source: string;
  /** "claude" when strategist and orchestrator calls hit the Anthropic API; "offline" when a deterministic stand-in made them. */
  brain: "claude" | "offline";
  orchestrator_model: string;
  llm_spend_usd: number;
  llm_calls: number;
  parent_selector: "clade" | "dgm";
  starting_capital_usd: number;
  notes: string[];
}

export interface MarketSeries {
  /** Regime label per segment, for background bands on charts. */
  regimes: { start: string; end: string; label: "bull" | "bear" | "chop" | "crash" | "recovery" }[];
  points: { t: string; sol: number; eth: number; epoch: number }[];
  /** Epoch number where the sealed holdout window starts. Points at or after it were never seen during evolution. */
  holdout_starts_at: string;
}

export type TaskType = "cross_chain_yield" | "liquidity_provision" | "liquidation_hunting" | "momentum";
export type ChainName = "solana" | "base";

export interface AgentRecord {
  id: string;
  name: string;
  /** null for the seed generation. */
  parent_id: string | null;
  second_parent_id: string | null;
  origin: "seed" | "mutation" | "crossover";
  generation: number;
  birth_epoch: number;
  /** null if alive at the end of the run. */
  death_epoch: number | null;
  status: "active" | "paused" | "dead";
  cause_of_death: string | null;
  task_type: TaskType;
  chain: ChainName;
  model: string;
  /** "task|chain|model" */
  niche: string;
  genome: {
    strategist_prompt: string;
    strategy_config: Record<string, unknown>;
    bandit_policies: string[];
    learned_rules: { id: string; text: string; confidence: number }[];
    strategist_interval_seconds: number;
  };
  /** Changes from the first parent's genome; empty for seeds. */
  genome_diff: { path: string; from: unknown; to: unknown }[];
  /** Short plain-English summary of what the mutation or crossover changed. */
  mutation_summary: string | null;
  capital_usd: number;
  gross_pnl_usd: number;
  llm_cost_usd: number;
  infra_cost_usd: number;
  net_pnl_usd: number;
  trade_count: number;
  win_rate: number;
  /** End-of-epoch equity, one point per epoch alive. */
  equity: { epoch: number; equity_usd: number }[];
  children: string[];
  /** Clade record used by the parent selector. */
  clade_wins: number;
  clade_losses: number;
  /** Distilled by the postmortem when the agent died. */
  obituary: string | null;
}

export interface EpochRecord {
  epoch: number;
  start: string;
  end: string;
  regime: string;
  alive: number;
  born: string[];
  died: string[];
  paused: string[];
  population_net_usd: number;
  epoch_net_usd: number;
  llm_cost_usd: number;
  best_agent_id: string | null;
  /** Gini-Simpson diversity over (task, chain, model). */
  diversity: number;
  niches_filled: number;
  /** Share of living agents per lineage root, for the Muller plot. */
  lineage_share: Record<string, number>;
}

export interface RunEvent {
  epoch: number;
  at: string;
  type: "birth" | "death" | "pause" | "resume" | "proposal_rejected" | "strategist" | "milestone";
  agent_id: string | null;
  text: string;
}

export interface StrategistDecision {
  epoch: number;
  at: string;
  agent_id: string;
  model: string;
  reasoning: string;
  action_signal: string;
  config_changes: Record<string, unknown>;
  cost_usd: number;
  input_tokens: number;
  output_tokens: number;
}

export interface OffspringProposal {
  id: string;
  epoch: number;
  parent_id: string;
  second_parent_id: string | null;
  method: "mutation" | "crossover";
  child_id: string | null;
  verdict: "approved" | "rejected";
  /** Gate that rejected it, if any. */
  rejected_at: "novelty" | "quality" | "adversarial" | "backtest" | "significance" | null;
  rationale: string;
  quality_note: string | null;
  bull_case: string | null;
  bear_case: string | null;
  synthesis: string | null;
  backtest: { pnl_usd: number; parent_pnl_usd: number; z_score: number; trades: number } | null;
}

export interface Lesson {
  epoch: number;
  agent_id: string;
  category: string;
  text: string;
}

export interface ArchiveSnapshot {
  epoch: number;
  cells: { task_type: TaskType; chain: ChainName; model: string; elite_id: string | null; fitness_usd: number | null }[];
}

export interface HoldoutResult {
  start: string;
  end: string;
  /** Final living population on unseen data. */
  evolved: { agent_id: string; net_pnl_usd: number; trades: number }[];
  /** The seed generation, unmodified, on the same unseen data. */
  seeds: { agent_id: string; net_pnl_usd: number; trades: number }[];
  evolved_mean_usd: number;
  seeds_mean_usd: number;
  /** Buy-and-hold SOL/ETH 50/50 with the same capital. */
  buy_and_hold_usd: number;
}
