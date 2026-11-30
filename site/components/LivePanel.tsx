"use client";

// Optional live panel fed by the running swarm's public endpoint
// (internal/api/public.go). Only active when NEXT_PUBLIC_LIVE_FEED_URL is set
// at build time; otherwise it renders nothing and makes no network calls.
// Everything from the feed is untrusted: it is validated field by field and
// rendered as React text, never as HTML.

import { useEffect, useState } from "react";
import { CHAIN_LABEL, TASK_LABEL, fmtUsd, modelLabel } from "@/lib/derive";
import type { ChainName, TaskType } from "@/lib/run-bundle";

export const LIVE_FEED_URL = process.env.NEXT_PUBLIC_LIVE_FEED_URL ?? "";
const POLL_MS = 30_000;
const TIMEOUT_MS = 15_000;
// The swarm runs on a free host that sleeps when idle and takes about a
// minute to wake, so the first request gets a longer leash.
const WAKE_TIMEOUT_MS = 90_000;
const SLOW_MS = 6_000;

interface LiveRow {
  id: string;
  name: string;
  task: string;
  chain: string;
  model: string;
  nodeClass: string;
  status: string;
  generation: number;
  net: number;
  trades: number;
}
interface LiveDeath {
  name: string;
  lifespan: number | null;
  net: number | null;
  category: string;
  lesson: string;
  at: string | null;
}
interface LiveFeed {
  network: string;
  paperOnly: boolean;
  updatedAt: string | null;
  totals: { agents: number; alive: number; dead: number; funded: number; shadow: number; net: number; llmMonth: number };
  leaderboard: LiveRow[];
  deaths: LiveDeath[];
  equity: { at: number; usd: number }[];
}

const str = (v: unknown, max = 200): string => (typeof v === "string" ? v.slice(0, max) : "");
const num = (v: unknown): number | null => (typeof v === "number" && Number.isFinite(v) ? v : null);
const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const time = (v: unknown): string | null => {
  const s = str(v, 64);
  return s && !Number.isNaN(Date.parse(s)) ? s : null;
};

function parseFeed(raw: unknown): LiveFeed | null {
  const r = obj(raw);
  const network = str(r.network, 40);
  if (!network) return null;
  const t = obj(r.totals);
  return {
    network,
    paperOnly: r.paper_only === true,
    updatedAt: time(r.updated_at),
    totals: {
      agents: num(t.agents) ?? 0,
      alive: num(t.alive) ?? 0,
      dead: num(t.dead) ?? 0,
      funded: num(t.funded) ?? 0,
      shadow: num(t.shadow) ?? 0,
      net: num(t.net_pnl_usd) ?? 0,
      llmMonth: num(t.llm_spend_month_usd) ?? 0,
    },
    leaderboard: arr(r.leaderboard)
      .slice(0, 10)
      .map((x) => {
        const o = obj(x);
        return {
          id: str(o.id, 80),
          name: str(o.name, 80) || "unnamed agent",
          task: str(o.task_type, 40),
          chain: str(o.chain, 20),
          model: str(o.model, 60),
          nodeClass: str(o.node_class, 20),
          status: str(o.status, 20),
          generation: num(o.generation) ?? 0,
          net: num(o.net_pnl_usd) ?? 0,
          trades: num(o.total_trades) ?? 0,
        };
      }),
    deaths: arr(r.recent_deaths).map((x) => {
      const o = obj(x);
      return {
        name: str(o.agent_name, 80) || "unnamed agent",
        lifespan: num(o.lifespan_epochs),
        net: num(o.net_pnl_usd),
        category: str(o.category, 40),
        lesson: str(o.lesson, 400),
        at: time(o.at),
      };
    }),
    equity: arr(r.equity_curve)
      .map((x) => {
        const o = obj(x);
        const at = time(o.at);
        const usd = num(o.equity_usd);
        return at && usd !== null ? { at: Date.parse(at), usd } : null;
      })
      .filter((p): p is { at: number; usd: number } => p !== null)
      .sort((a, b) => a.at - b.at),
  };
}

export function networkLabel(network: string, paperOnly: boolean): string {
  if (network === "mainnet-readonly") return "Live on mainnet prices, paper trades only";
  if (network === "devnet") return paperOnly ? "Live on devnet, paper trades only" : "Live on devnet";
  return paperOnly ? `Live feed (${network}), paper trades only` : `Live feed (${network})`;
}

function ago(iso: string | null, now: number): string {
  if (!iso) return "at an unknown time";
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (s < 45) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} minute${m === 1 ? "" : "s"} ago`;
  const h = Math.round(m / 60);
  if (h < 48) return `${h} hour${h === 1 ? "" : "s"} ago`;
  const d = Math.round(h / 24);
  return `${d} days ago`;
}

const label = <K extends string>(map: Record<K, string>, k: string): string => (k in map ? map[k as K] : k.replace(/_/g, " "));

function Sparkline({ points }: { points: { at: number; usd: number }[] }) {
  if (points.length < 2) return null;
  const W = 320, H = 70, pad = 4;
  const t0 = points[0].at, t1 = points[points.length - 1].at;
  const lo = Math.min(...points.map((p) => p.usd)), hi = Math.max(...points.map((p) => p.usd));
  const x = (t: number) => pad + ((t - t0) / (t1 - t0 || 1)) * (W - 2 * pad);
  const y = (v: number) => H - pad - ((v - lo) / (hi - lo || 1)) * (H - 2 * pad);
  const d = points.map((p, i) => `${i ? "L" : "M"}${x(p.at).toFixed(1)} ${y(p.usd).toFixed(1)}`).join(" ");
  const first = points[0].usd, last = points[points.length - 1].usd;
  return (
    <svg className="live-spark" viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Swarm equity went from ${fmtUsd(first)} to ${fmtUsd(last)}`}>
      <path d={d} fill="none" stroke={last >= first ? "var(--lagoon)" : "var(--amber)"} strokeWidth={2} />
    </svg>
  );
}

type State = { kind: "loading" } | { kind: "ok"; feed: LiveFeed } | { kind: "offline"; last: LiveFeed | null };

export default function LivePanel({ full = false }: { full?: boolean }) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [now, setNow] = useState(() => Date.now());
  const [slow, setSlow] = useState(false);

  useEffect(() => {
    if (!LIVE_FEED_URL) return;
    let alive = true;
    let ctrl: AbortController | null = null;
    let inFlight = false;
    let everOk = false;
    const slowTimer = setTimeout(() => alive && setSlow(true), SLOW_MS);
    const load = async () => {
      if (document.visibilityState === "hidden" || inFlight) return;
      inFlight = true;
      ctrl = new AbortController();
      const timeout = setTimeout(() => ctrl?.abort(), everOk ? TIMEOUT_MS : WAKE_TIMEOUT_MS);
      try {
        const res = await fetch(LIVE_FEED_URL, { signal: ctrl.signal, cache: "no-store", credentials: "omit" });
        if (!res.ok) throw new Error(String(res.status));
        const feed = parseFeed(await res.json());
        if (!feed) throw new Error("bad feed");
        everOk = true;
        if (alive) setState({ kind: "ok", feed });
      } catch {
        if (alive) setState((s) => ({ kind: "offline", last: s.kind === "ok" ? s.feed : s.kind === "offline" ? s.last : null }));
      } finally {
        inFlight = false;
        clearTimeout(timeout);
        if (alive) setNow(Date.now());
      }
    };
    load();
    const poll = setInterval(load, POLL_MS);
    const tick = setInterval(() => setNow(Date.now()), 15_000);
    const onVisible = () => document.visibilityState === "visible" && load();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      alive = false;
      ctrl?.abort();
      clearTimeout(slowTimer);
      clearInterval(poll);
      clearInterval(tick);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, []);

  if (!LIVE_FEED_URL) return null;

  const feed = state.kind === "ok" ? state.feed : state.kind === "offline" ? state.last : null;
  const death = feed?.deaths.slice().sort((a, b) => (b.at ? Date.parse(b.at) : 0) - (a.at ? Date.parse(a.at) : 0))[0];

  return (
    <section className={`wrap section live${full ? " live-full" : ""}`} aria-labelledby="live-title">
      <div className="live-head">
        {full ? (
          <h1 id="live-title">
            <span className={`live-dot${state.kind === "ok" ? " is-on" : ""}`} aria-hidden="true" />
            Live now
          </h1>
        ) : (
          <h2 id="live-title">
            <span className={`live-dot${state.kind === "ok" ? " is-on" : ""}`} aria-hidden="true" />
            Live now
          </h2>
        )}
        {feed && (
          <ul className="badges">
            <li className="badge badge-live">{networkLabel(feed.network, feed.paperOnly)}</li>
          </ul>
        )}
        <p className="live-status" aria-live="polite">
          {state.kind === "loading" &&
            (slow
              ? "Waking the live swarm. It runs on a free host that sleeps when idle, so this can take a minute."
              : "Connecting to the live swarm")}
          {state.kind === "ok" && `Updated ${ago(feed?.updatedAt ?? null, now)}`}
          {state.kind === "offline" &&
            (feed ? `Live swarm offline. Showing the last update, from ${ago(feed.updatedAt, now)}.` : "Live swarm offline. It will be checked again shortly.")}
        </p>
      </div>
      {feed && (
        <>
          <dl className="ledger compact live-totals">
            <div>
              <dt>alive</dt>
              <dd>
                {feed.totals.alive}
                <span className="of"> of {feed.totals.agents}</span>
              </dd>
            </div>
            <div>
              <dt>died</dt>
              <dd>{feed.totals.dead}</dd>
            </div>
            <div>
              <dt>funded and shadow agents</dt>
              <dd>
                {feed.totals.funded}
                <span className="of"> and {feed.totals.shadow}</span>
              </dd>
            </div>
            <div>
              <dt>net P&amp;L{feed.paperOnly ? " (paper)" : ""}</dt>
              <dd className={feed.totals.net >= 0 ? "pos" : "neg"}>{fmtUsd(feed.totals.net, { sign: true })}</dd>
            </div>
            <div>
              <dt>LLM spend this month</dt>
              <dd>{fmtUsd(feed.totals.llmMonth)}</dd>
            </div>
          </dl>
          <div className="live-grid">
            <div className="table-scroll">
              <table className="table">
                <caption className="visually-hidden">Top {feed.leaderboard.length} live agents by net P&amp;L</caption>
                <thead>
                  <tr>
                    <th scope="col" className="rank">#</th>
                    <th scope="col">Agent</th>
                    <th scope="col" className="num">Net P&amp;L</th>
                    <th scope="col" className="num">Trades</th>
                    <th scope="col">Niche</th>
                  </tr>
                </thead>
                <tbody>
                  {feed.leaderboard.map((r, i) => (
                    <tr key={r.id || i} className={r.status === "dead" ? "row-dead" : undefined}>
                      <td className="rank">{i + 1}</td>
                      <th scope="row">
                        <span className="live-name">{r.name}</span>
                        {r.nodeClass && <span className="pill">{r.nodeClass}</span>}
                        {r.status && r.status !== "active" && <span className="pill">{r.status}</span>}
                      </th>
                      <td className={`num ${r.net >= 0 ? "pos" : "neg"}`}>{fmtUsd(r.net, { sign: true })}</td>
                      <td className="num">{r.trades}</td>
                      <td className="niche">
                        {label(TASK_LABEL as Record<TaskType, string>, r.task)}, {label(CHAIN_LABEL as Record<ChainName, string>, r.chain)},{" "}
                        {modelLabel(r.model)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div>
              {feed.equity.length > 1 && (
                <figure className="mini">
                  <figcaption className="mini-title">
                    Swarm equity<span className="dim"> {feed.paperOnly ? "paper, " : ""}since the feed started</span>
                  </figcaption>
                  <Sparkline points={feed.equity} />
                </figure>
              )}
              {death && (
                <article className="obit">
                  <p className="obit-head">
                    <span className="dagger big" aria-hidden="true">†</span> <span className="live-name">{death.name}</span>
                    <span className="dim">
                      , died {ago(death.at, now)}
                      {death.lifespan !== null ? ` after ${death.lifespan} epoch${death.lifespan === 1 ? "" : "s"}` : ""}
                      {death.net !== null ? `, ${fmtUsd(death.net, { sign: true })}` : ""}
                    </span>
                  </p>
                  {death.lesson && (
                    <p className="lesson">
                      <span className="dim">Lesson{death.category ? ` (${death.category.replace(/_/g, " ")})` : ""}:</span> {death.lesson}
                    </p>
                  )}
                </article>
              )}
            </div>
          </div>
        </>
      )}
    </section>
  );
}
