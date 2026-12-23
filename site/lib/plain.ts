// The four trades in words anyone can follow.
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
