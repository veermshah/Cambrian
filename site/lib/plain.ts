// The trades, deaths and mutations in words anyone can follow.
import type { TaskType } from "./run-bundle";

export const PLAIN: Record<TaskType, { title: string; text: string }> = {
  momentum: { title: "Momentum", text: "Buys a coin once its price has started to climb, and sells when it turns." },
  cross_chain_yield: { title: "Yield rotation", text: "Lends out dollars where they earn the most interest, and moves them when another lender pays more." },
  liquidity_provision: { title: "Liquidity provision", text: "Keeps both sides of a trading pair on offer, and earns a small fee on every swap." },
  liquidation_hunting: { title: "Liquidation hunting", text: "Pays back loans that have run short of collateral, and keeps the bonus for doing it." },
};

const VERB: Record<string, (t: { usd: string; pair: string; venue: string }) => string> = {
  momentum_enter: (t) => `bought ${t.usd} of ${asset(t.pair)}`,
  momentum_exit: (t) => `sold ${t.usd} of ${asset(t.pair)}`,
  lp_open: (t) => `put ${t.usd} on offer in the ${t.pair} pool`,
  lp_close: (t) => `took ${t.usd} out of the ${t.pair} pool`,
  yield_enter: (t) => `lent ${t.usd} on ${t.venue}`,
  yield_exit: (t) => `took ${t.usd} back from ${t.venue}`,
  bridge: (t) => `moved ${t.usd} to the other chain`,
  liquidation: (t) => `paid back a ${t.usd} loan on ${t.venue}`,
};
const asset = (pair: string) => pair.split("/").find((x) => !/USD/i.test(x)) ?? pair;

export function tradeInWords(kind: string, usd: string, pair: string, venue: string): string {
  const v = venue.replace(/_/g, " ").replace(/\bv(\d)/, "v$1").replace(/^\w/, (c) => c.toUpperCase());
  return (VERB[kind] ?? ((t) => `${kind.replace(/_/g, " ")}, ${t.usd}`))({ usd, pair, venue: v || "a lender" });
}

const CAUSE: Record<string, string> = {
  consecutive_losing_epochs: "lost money too many days in a row",
  outcompeted: "was the weakest when a newborn needed the room",
  max_drawdown_exceeded: "fell too far from its best day",
  balance_below_minimum: "ran out of money",
  operating_debt_exceeded: "could not pay its own costs",
  heartbeat_missing: "stopped responding",
};
export function causeInWords(cause: string): string {
  return CAUSE[cause] ?? cause.replace(/_/g, " ");
}

const SETTING: Record<string, string> = {
  strategist_interval_seconds: "time between consultations",
  strategist_prompt: "instructions",
  strategist_model: "adviser",
  max_daily_trades: "trades a day",
  max_daily_liquidations: "liquidations a day",
  max_position_size_usd: "most spent on one trade",
  max_position_size_pct: "share of its money in one trade",
  stop_loss_per_trade_pct: "loss it accepts before selling",
  entry_threshold_pct: "rise that makes it buy",
  exit_threshold_pct: "gain that makes it sell",
  lookback_minutes: "how far back it looks",
  check_interval_secs: "time between looks at the market",
  range_width_pct: "width of its price band",
  rebalance_threshold_pct: "drift before it re-centres",
  rebalance_interval_secs: "time between moves",
  min_yield_diff_bps: "extra interest it moves for",
  min_profit_usd: "smallest profit worth the trouble",
  min_capital_to_operate: "least money it works with",
  estimated_daily_turnover: "expected daily turnover",
  max_single_protocol_pct: "share of its money with one lender",
};

function settingValue(key: string, v: unknown): string {
  if (typeof v !== "number") return typeof v === "string" ? v.replace(/_/g, " ") : JSON.stringify(v);
  const r = (x: number, d = 2) => String(Number(x.toFixed(d)));
  const count = (x: string, unit: string) => `${x} ${unit}${x === "1" ? "" : "s"}`;
  if (/_pct$|turnover$/.test(key)) return `${r(v * 100)}%`;
  if (/_bps$/.test(key)) return `${r(v / 100, 3)} points`;
  if (/_usd$|capital/.test(key)) return `$${r(v)}`;
  const minutes = /_secs$|_seconds$/.test(key) ? v / 60 : /_minutes$/.test(key) ? v : null;
  if (minutes !== null) return minutes >= 90 ? count(r(minutes / 60, 1), "hour") : count(r(minutes, 1), "minute");
  return r(v);
}

/** One changed gene, in words. Long text such as a rewritten prompt is only named. */
export function changeInWords(d: { path: string; from: unknown; to: unknown }): { what: string; from: string; to: string } | null {
  // A child that took up its other parent's trade swaps whole sets of genes; those are not changes to a gene.
  if (d.from === null || d.from === undefined || d.to === null || d.to === undefined) return null;
  const key = d.path.split(".").pop() ?? d.path;
  const what = SETTING[key] ?? key.replace(/_/g, " ");
  if (typeof d.to === "string" && d.to.length > 60) return { what, from: "", to: "rewritten" };
  const from = settingValue(key, d.from), to = settingValue(key, d.to);
  return from === to ? null : { what, from, to };
}
