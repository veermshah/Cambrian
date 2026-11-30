// Pure helpers shared by server and client components.
import type { AgentRecord, RunBundle, TaskType, ChainName } from "./run-bundle";

export const TASKS: TaskType[] = ["cross_chain_yield", "liquidity_provision", "liquidation_hunting", "momentum"];
export const CHAINS: ChainName[] = ["solana", "base"];

export const TASK_LABEL: Record<TaskType, string> = {
  cross_chain_yield: "Cross-chain yield",
  liquidity_provision: "Liquidity provision",
  liquidation_hunting: "Liquidation hunting",
  momentum: "Momentum",
};
export const TASK_SHORT: Record<TaskType, string> = {
  cross_chain_yield: "Yield",
  liquidity_provision: "LP",
  liquidation_hunting: "Liquidations",
  momentum: "Momentum",
};
export const CHAIN_LABEL: Record<ChainName, string> = { solana: "Solana", base: "Base" };

/** "claude-sonnet-5-5" -> "Sonnet 5.5"; unknown ids pass through. */
export function modelLabel(id: string): string {
  const m = /^claude-([a-z]+)-(\d+)-(\d+)/.exec(id);
  if (!m) return id;
  return `${m[1][0].toUpperCase()}${m[1].slice(1)} ${m[2]}.${m[3]}`;
}
export function modelFamily(id: string): string {
  const m = /^claude-([a-z]+)/.exec(id);
  return m ? m[1][0].toUpperCase() + m[1].slice(1) : id;
}

/** Models in the order they appear in the bundle, cheapest family first when recognisable. */
export function modelsIn(bundle: RunBundle): string[] {
  const seen = new Set<string>();
  for (const a of bundle.agents) seen.add(a.model);
  for (const s of bundle.archive) for (const c of s.cells) seen.add(c.model);
  const rank = (m: string) => (m.includes("haiku") ? 0 : m.includes("sonnet") ? 1 : m.includes("opus") ? 2 : 3);
  return [...seen].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}

export function fmtUsd(x: number, opts: { sign?: boolean; digits?: number } = {}): string {
  const digits = opts.digits ?? (Math.abs(x) >= 1000 ? 0 : 2);
  const s = Math.abs(x).toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
  const sign = x < 0 ? "−" : opts.sign && x > 0 ? "+" : "";
  return `${sign}$${s}`;
}
export function fmtPct(x: number, digits = 0): string {
  return `${(x * 100).toFixed(digits)}%`;
}
export function fmtInt(x: number): string {
  return x.toLocaleString("en-US");
}
export function fmtDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
}
export function fmtDateShort(iso: string): string {
  return new Date(iso).toLocaleDateString("en-US", { month: "short", day: "numeric", timeZone: "UTC" });
}

// ---- colour: diverging P&L scale, loss (amber) -> neutral -> profit (lagoon)

const LOSS = [235, 164, 74];
const MID = [122, 138, 150];
const GAIN = [82, 199, 184];
function mix(a: number[], b: number[], t: number): string {
  const c = a.map((v, i) => Math.round(v + (b[i] - v) * t));
  return `rgb(${c[0]} ${c[1]} ${c[2]})`;
}
/** Colour for a P&L value, saturating at +/- `scale`. */
export function pnlColor(x: number, scale: number): string {
  const t = Math.max(-1, Math.min(1, x / (scale || 1)));
  const eased = Math.sign(t) * Math.sqrt(Math.abs(t));
  return eased < 0 ? mix(MID, LOSS, -eased) : mix(MID, GAIN, eased);
}
export function pnlScale(agents: Pick<AgentRecord, "net_pnl_usd">[]): number {
  const xs = agents.map((a) => Math.abs(a.net_pnl_usd)).sort((a, b) => a - b);
  if (!xs.length) return 1;
  // 90th percentile so one outlier doesn't wash everything grey.
  return Math.max(1, xs[Math.floor(xs.length * 0.9)] ?? xs[xs.length - 1]);
}

// Distinct hues for lineage roots (Muller plot, tree root labels).
const LINEAGE_HUES = ["#52c7b8", "#eba44a", "#a99ce0", "#7fb2e5", "#d98aa8", "#b9c66a", "#e08560", "#6fd3e0", "#c9a77c", "#8fd19e"];
export function lineageColor(index: number): string {
  return LINEAGE_HUES[index % LINEAGE_HUES.length];
}

export function rootId(agent: AgentRecord, byId: Map<string, AgentRecord>): string {
  let cur = agent;
  const guard = new Set<string>();
  while (cur.parent_id && byId.has(cur.parent_id) && !guard.has(cur.id)) {
    guard.add(cur.id);
    cur = byId.get(cur.parent_id)!;
  }
  return cur.id;
}

export function agentMap(bundle: RunBundle): Map<string, AgentRecord> {
  return new Map(bundle.agents.map((a) => [a.id, a]));
}

export const REGIME_FILL: Record<string, string> = {
  bull: "var(--regime-bull)",
  bear: "var(--regime-bear)",
  chop: "var(--regime-chop)",
  crash: "var(--regime-crash)",
  recovery: "var(--regime-recovery)",
};

export function brainLabel(brain: RunBundle["run"]["brain"]): string {
  return brain === "claude" ? "Brain: Claude" : "Brain: offline stand-in";
}
export function modeLabel(mode: RunBundle["run"]["mode"]): string {
  return mode === "devnet" ? "Live devnet" : "Simulated market";
}
export function isSampleRun(bundle: RunBundle): boolean {
  return bundle.run.notes.some((n) => /generated sample/i.test(n)) || /sample/i.test(bundle.run.title);
}

export function headline(bundle: RunBundle) {
  const deaths = bundle.agents.filter((a) => a.status === "dead").length;
  const maxGen = Math.max(0, ...bundle.agents.map((a) => a.generation));
  const crossovers = bundle.agents.filter((a) => a.origin === "crossover").length;
  const rejected = bundle.proposals.filter((p) => p.verdict === "rejected").length;
  return {
    lived: bundle.agents.length,
    deaths,
    alive: bundle.agents.length - deaths,
    maxGen,
    crossovers,
    proposals: bundle.proposals.length,
    rejected,
    evolved: bundle.holdout.evolved_mean_usd,
    seeds: bundle.holdout.seeds_mean_usd,
    hold: bundle.holdout.buy_and_hold_usd,
  };
}

/** Gene values for display: long floats trimmed to 4 decimals. */
export function fmtGene(v: unknown): string {
  if (v === null || v === undefined) return "none";
  if (typeof v === "number") return Number.isInteger(v) ? String(v) : String(Number(v.toFixed(4)));
  if (typeof v === "object") return JSON.stringify(v, (_k, x) => (typeof x === "number" && !Number.isInteger(x) ? Number(x.toFixed(4)) : x));
  return String(v);
}

/**
 * Which LLM review gates actually ran. The bundle has no explicit flag, so
 * infer it: if no proposal carries review text or an LLM-gate rejection, the
 * gates were skipped (an offline run with no API key does this).
 */
export function llmGatesRan(bundle: RunBundle): boolean {
  return bundle.proposals.some(
    (p) => p.bull_case || p.bear_case || p.synthesis || p.rejected_at === "quality" || p.rejected_at === "adversarial",
  );
}
