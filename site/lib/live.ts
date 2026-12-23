"use client";

// The live swarm's public feed (internal/api/public.go), read and checked.
// Everything in it is untrusted: each field is validated here and only ever
// rendered as text.

import { useEffect, useState } from "react";
import { binomials } from "./names";
import type { TreeAgent, TreeData } from "./phylo";
import { layout } from "./phylo";
import type { ChainName, TaskType } from "./run-bundle";

export const LIVE_FEED_URL = process.env.NEXT_PUBLIC_LIVE_FEED_URL ?? "";
const POLL_MS = 30_000;
const TIMEOUT_MS = 15_000;
// The host sleeps when idle and takes about a minute to wake.
const WAKE_TIMEOUT_MS = 90_000;

export interface LiveAgent {
  id: string;
  /** Latin name shown on the site. */
  name: string;
  parent: string | null;
  second: string | null;
  task: TaskType;
  chain: ChainName;
  funded: boolean;
  status: string;
  generation: number;
  net: number;
  born: string;
  died: string | null;
  cause: string;
}
export interface LiveTrade { id: string; name: string; task: string; chain: string; kind: string; venue: string; pair: string; usd: number; pnl: number; at: string }
export interface LiveDeath { name: string; lifespan: number | null; net: number | null; lesson: string; at: string | null }
export interface LiveEpoch { n: number; at: string; alive: number; born: number; died: number; net: number }
export interface LiveFeed {
  updatedAt: string | null;
  paperOnly: boolean;
  network: string;
  notional: number;
  cadence: number;
  nextEpochAt: string | null;
  claude: { strategists: boolean; reviews: boolean };
  llmMonth: number;
  net: number;
  agents: LiveAgent[];
  epochs: LiveEpoch[];
  trades: LiveTrade[];
  deaths: LiveDeath[];
}

const TASKS = ["cross_chain_yield", "liquidity_provision", "liquidation_hunting", "momentum"];
const str = (v: unknown, max = 200): string => (typeof v === "string" ? v.slice(0, max) : "");
const num = (v: unknown): number | null => (typeof v === "number" && Number.isFinite(v) ? v : null);
const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const time = (v: unknown): string | null => {
  const s = str(v, 64);
  return s && !Number.isNaN(Date.parse(s)) ? s : null;
};

export function parseFeed(raw: unknown): LiveFeed | null {
  const r = obj(raw);
  const network = str(r.network, 40);
  if (!network || !Array.isArray(r.tree)) return null;
  const totals = obj(r.totals), brain = obj(r.brain);

  const operator = new Map<string, string>(); // operator name -> id
  const agents: LiveAgent[] = [];
  for (const x of r.tree.slice(0, 200)) {
    const o = obj(x);
    const id = str(o.id, 80), born = time(o.born_at), task = str(o.task_type, 40), chain = str(o.chain, 20);
    if (!id || !born || !TASKS.includes(task) || (chain !== "solana" && chain !== "base")) continue;
    operator.set(str(o.name, 120), id);
    agents.push({
      id, name: "", task: task as TaskType, chain, born,
      parent: str(o.parent_id, 80) || null,
      second: str(o.second_parent_id, 80) || null,
      funded: o.node_class === "funded",
      status: str(o.status, 20),
      generation: num(o.generation) ?? 0,
      net: num(o.net_pnl_usd) ?? 0,
      died: time(o.died_at),
      cause: str(o.cause_of_death, 80),
    });
  }
  agents.sort((a, b) => a.born.localeCompare(b.born) || a.id.localeCompare(b.id));
  const names = binomials(agents);
  for (const a of agents) a.name = names.get(a.id)!;
  const nameOf = (op: string) => names.get(operator.get(op) ?? "") ?? "An earlier agent";

  return {
    network,
    paperOnly: r.paper_only === true,
    updatedAt: time(r.updated_at),
    notional: num(r.paper_notional_usd) ?? 0,
    cadence: num(r.epoch_cadence_seconds) ?? 0,
    nextEpochAt: time(r.next_epoch_at),
    claude: { strategists: brain.strategists === true, reviews: brain.reviews === true },
    llmMonth: num(totals.llm_spend_month_usd) ?? 0,
    net: num(totals.net_pnl_usd) ?? 0,
    agents,
    epochs: arr(r.epochs).flatMap((x) => {
      const o = obj(x), n = num(o.number), at = time(o.at);
      return n !== null && at ? [{ n, at, alive: num(o.alive) ?? 0, born: num(o.born) ?? 0, died: num(o.died) ?? 0, net: num(o.net_usd) ?? 0 }] : [];
    }),
    trades: arr(r.recent_trades).slice(0, 20).flatMap((x) => {
      const o = obj(x), at = time(o.at), op = str(o.agent_name, 120);
      if (!at) return [];
      return [{
        id: operator.get(op) ?? "", name: nameOf(op), at,
        task: str(o.task_type, 40), chain: str(o.chain, 20), kind: str(o.kind, 40), venue: str(o.venue, 40),
        pair: str(o.pair, 40), usd: num(o.amount_usd) ?? 0, pnl: num(o.pnl_usd) ?? 0,
      }];
    }),
    deaths: arr(r.recent_deaths).slice(0, 10).map((x) => {
      const o = obj(x);
      return { name: nameOf(str(o.agent_name, 120)), lifespan: num(o.lifespan_epochs), net: num(o.net_pnl_usd), lesson: str(o.lesson, 400), at: time(o.at) };
    }),
  };
}

/** The live family tree in the shape the recorded runs use, one column per day. */
export function liveTree(feed: LiveFeed): TreeData {
  const first = feed.epochs[0]?.n ?? 1;
  const N = Math.max(1, feed.epochs.length);
  // An event belongs to the last epoch that had started by then.
  const column = (iso: string) => feed.epochs.filter((e) => Date.parse(e.at) <= Date.parse(iso) + 60_000).length;
  const agents: TreeAgent[] = feed.agents.map((a) => {
    const born = Math.max(a.parent ? 1 : 0, Math.min(N, column(a.born)));
    const died = a.died ? Math.max(born || 1, Math.min(N, column(a.died))) : null;
    const from = a.parent ? born : Math.max(1, born);
    return {
      id: a.id, name: a.name, parent: a.parent, second: a.second,
      origin: a.second ? "crossover" : a.parent ? "mutation" : "seed",
      gen: a.generation, born: from, died,
      status: a.status === "dead" ? "dead" : a.status === "paused" ? "paused" : "active",
      net: a.net, task: a.task, chain: a.chain, model: "", summary: null,
      cause: a.cause ? a.cause.replace(/_/g, " ") : null,
      track: Array.from({ length: (died ?? N) - from + 1 }, (_, i) => [from + i, a.net] as [number, number]),
    };
  });
  return {
    agents,
    epochs: feed.epochs.map((e) => ({ epoch: e.n - first + 1, regime: "", alive: e.alive, born: e.born, died: e.died })),
    epochCount: N,
    ...layout(agents),
  };
}

export type LiveState = { kind: "loading" } | { kind: "ok"; feed: LiveFeed } | { kind: "waking"; feed: LiveFeed | null } | { kind: "offline"; feed: LiveFeed | null };

/** Shows the site's cached snapshot first, then the swarm itself, then polls. */
export function useLive(): LiveState {
  const [state, setState] = useState<LiveState>({ kind: "loading" });
  useEffect(() => {
    if (!LIVE_FEED_URL) return;
    let alive = true, inFlight = false, everOk = false;
    let ctrl: AbortController | null = null;
    fetch("/api/live/")
      .then((r) => (r.ok ? r.json() : null))
      .then((raw) => {
        const feed = parseFeed(raw);
        if (alive && !everOk) setState((s) => (s.kind === "ok" ? s : { kind: "waking", feed }));
      })
      .catch(() => alive && setState((s) => (s.kind === "loading" ? { kind: "waking", feed: null } : s)));
    const load = async () => {
      if (document.visibilityState === "hidden" || inFlight) return;
      inFlight = true;
      ctrl = new AbortController();
      const timeout = setTimeout(() => ctrl?.abort(), everOk ? TIMEOUT_MS : WAKE_TIMEOUT_MS);
      try {
        const res = await fetch(LIVE_FEED_URL, { signal: ctrl.signal, cache: "no-store", credentials: "omit" });
        const feed = res.ok ? parseFeed(await res.json()) : null;
        if (!feed) throw new Error("no usable feed");
        everOk = true;
        if (alive) setState({ kind: "ok", feed });
      } catch {
        if (alive) setState((s) => ({ kind: "offline", feed: "feed" in s ? s.feed : null }));
      } finally {
        inFlight = false;
        clearTimeout(timeout);
      }
    };
    void load();
    const poll = setInterval(load, POLL_MS);
    const onVisible = () => document.visibilityState === "visible" && void load();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      alive = false;
      ctrl?.abort();
      clearInterval(poll);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, []);
  return state;
}
