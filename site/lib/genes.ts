// From genome to body: which animal an agent is, and what each setting does
// to its shape. The mapping is the project film's, so an agent looks the
// same here as it does there.
import type { ChainName, TaskType } from "./run-bundle";
import type { Genes } from "./engraver/rigs";

export type Kind = "waptia" | "aysheaia" | "anomalocaris" | "opabinia" | "hallucigenia" | "wiwaxia" | "marrella" | "pikaia";

const KINDS: Record<TaskType, Record<ChainName, Kind>> = {
  momentum: { solana: "waptia", base: "aysheaia" },
  cross_chain_yield: { solana: "anomalocaris", base: "opabinia" },
  liquidity_provision: { solana: "hallucigenia", base: "wiwaxia" },
  liquidation_hunting: { solana: "marrella", base: "pikaia" },
};

export function kindOf(task: string, chain: string): Kind {
  return KINDS[task as TaskType]?.[chain as ChainName] ?? "waptia";
}

export interface Body {
  kind: Kind;
  genes: Genes;
}

/** What bodyOf needs; an AgentRecord fits, and so does a live agent with only a task and a chain. */
export interface BodySource {
  id: string;
  task_type: string;
  chain: string;
  model?: string;
  genome?: { strategy_config: Record<string, unknown>; strategist_interval_seconds: number };
}

const EYE: [string, number][] = [["haiku", 1], ["sonnet", 1.12], ["opus", 1.25]];

function hash(s: string): number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}

export function bodyOf(a: BodySource): Body {
  const kind = kindOf(a.task_type, a.chain);
  const c = a.genome?.strategy_config ?? {};
  // A gene missing from the config keeps the founder's value; the clamp keeps
  // extreme mutants drawable.
  const num = (key: string, fallback: number) => (typeof c[key] === "number" ? (c[key] as number) : fallback);
  const within = (x: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, x));
  const genes: Genes = {
    chain: a.chain,
    seed: 1 + (hash(a.id) % 97),
    eyeSize: EYE.find(([m]) => a.model?.includes(m))?.[1] ?? 1,
  };
  switch (kind) {
    case "waptia":
    case "aysheaia":
      genes.limbs = within(Math.round(num("max_daily_trades", 6)), 1, 14);
      genes.rings = within(Math.round(num("lookback_minutes", 240) / 20), 5, 24);
      genes.tail = within(num("stop_loss_per_trade_pct", 0.05) / 0.05, 0.4, 2.2);
      genes.shell = within(num("max_position_size_pct", 0.5) / 0.5, 0.3, 1.8);
      genes.feeler = within((a.genome?.strategist_interval_seconds ?? 28800) / 28800, 0.4, 1.8);
      break;
    case "hallucigenia":
    case "wiwaxia":
      genes.spine = within(num("range_width_pct", 0.1) / 0.21, 0.25, 1.8);
      break;
    case "marrella":
      genes.limbs = within(Math.round(num("max_daily_liquidations", 10)), 3, 22);
      genes.horn = within(0.55 + (0.45 * num("max_position_size_usd", 500)) / 500, 0.55, 1.6);
      break;
    case "pikaia":
      genes.chevrons = within(Math.round(3 * num("max_daily_liquidations", 10)), 9, 60);
      genes.deep = within(0.6 + (0.4 * num("max_position_size_usd", 500)) / 500, 0.6, 1.5);
      break;
    case "anomalocaris":
    case "opabinia":
      genes.lobes = within(5 + Math.floor(num("rebalance_interval_secs", 21600) / 3600), 6, 18);
      genes.claws = within(0.55 + num("min_yield_diff_bps", 75) / 60, 0.55, 1.15);
  }
  return { kind, genes };
}

/** What a reader can see in an agent's body, in words. */
export function anatomy(a: BodySource): { part: string; means: string }[] {
  const c = a.genome?.strategy_config ?? {};
  const n = (key: string) => (typeof c[key] === "number" ? (c[key] as number) : null);
  const pct = (x: number) => `${Number((x * 100).toFixed(1))}%`;
  const usd = (x: number) => `$${Math.round(x).toLocaleString("en-US")}`;
  const hours = (s: number) => (s >= 3600 ? `${Number((s / 3600).toFixed(1))} hours` : `${Math.round(s / 60)} minutes`);
  const out: { part: string; means: string }[] = [];
  const add = (part: string, key: string, means: (x: number) => string) => {
    const x = n(key);
    if (x !== null) out.push({ part, means: means(x) });
  };
  switch (kindOf(a.task_type, a.chain)) {
    case "waptia":
    case "aysheaia":
      add("Limbs", "max_daily_trades", (x) => `Up to ${Math.round(x)} trades a day`);
      add("Body rings", "lookback_minutes", (x) => `Looks back ${hours(x * 60)}`);
      add("Tail", "stop_loss_per_trade_pct", (x) => `Cuts losses at ${pct(x)}`);
      add("Shell", "max_position_size_pct", (x) => `Puts up to ${pct(x)} of its money in one trade`);
      break;
    case "hallucigenia":
    case "wiwaxia":
      add("Spines", "range_width_pct", (x) => `Quotes prices in a band ${pct(x)} wide`);
      break;
    case "marrella":
      add("Limbs", "max_daily_liquidations", (x) => `Up to ${Math.round(x)} liquidations a day`);
      add("Horns", "max_position_size_usd", (x) => `Spends up to ${usd(x)} on each`);
      break;
    case "pikaia":
      add("Muscle bands", "max_daily_liquidations", (x) => `Up to ${Math.round(x)} liquidations a day`);
      add("Depth of body", "max_position_size_usd", (x) => `Spends up to ${usd(x)} on each`);
      break;
    case "anomalocaris":
    case "opabinia":
      add("Side lobes", "rebalance_interval_secs", (x) => `Moves its money every ${hours(x)} at most`);
      add("Claws", "min_yield_diff_bps", (x) => `Moves for ${Number((x / 100).toFixed(2))} points more interest`);
  }
  if (a.genome && ["waptia", "aysheaia"].includes(kindOf(a.task_type, a.chain)))
    out.push({ part: "Antennae", means: `Consults its strategist every ${hours(a.genome.strategist_interval_seconds)}` });
  return out;
}

/** Pose tints that colour the traits where a child differs most from its parent, as the film does. */
export function mutationTints(parent: BodySource, child: BodySource): Record<string, string> {
  const p = bodyOf(parent), c = bodyOf(child);
  const tints: Record<string, string> = {};
  if (p.kind !== c.kind) return tints;
  const parts: [string, string][] = [["limbs", "limbTint"], ["rings", "ringTint"], ["tail", "tailTint"], ["shell", "shellTint"], ["lobes", "lobeTint"]];
  const change = parts.flatMap(([gene, tint]) => {
    const a = p.genes[gene], b = c.genes[gene];
    return typeof a === "number" && typeof b === "number" && a ? [{ tint, by: Math.abs(b / a - 1) }] : [];
  });
  const top = Math.max(0, ...change.map((x) => x.by));
  for (const x of change) if (x.by > 0.02 && x.by >= 0.6 * top) tints[x.tint] = "#CB9A45";
  return tints;
}
