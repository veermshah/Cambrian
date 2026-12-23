"use client";

// The live swarm: agents trading on real prices with pretend money.
// "strip" is the one-line version on the front page.

import Link from "next/link";
import { useEffect, useState } from "react";
import Phylogeny from "./Phylogeny";
import Specimen from "./Specimen";
import { CHAIN_LABEL, fmtUsd } from "@/lib/derive";
import { bodyOf } from "@/lib/genes";
import { LIVE_FEED_URL, liveTree, useLive, type LiveAgent, type LiveFeed, type LiveState } from "@/lib/live";
import { PLAIN, causeInWords, tradeInWords } from "@/lib/plain";

function useNow(ms: number): number {
  const [now, setNow] = useState(0);
  useEffect(() => {
    setNow(Date.now());
    const t = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

function span(ms: number): string {
  const m = Math.round(ms / 60_000);
  if (m < 1) return "less than a minute";
  if (m < 60) return `${m} minute${m === 1 ? "" : "s"}`;
  const h = Math.round(m / 60);
  if (h < 48) return `${h} hour${h === 1 ? "" : "s"}`;
  return `${Math.round(h / 24)} days`;
}
const ago = (iso: string | null, now: number) => (iso && now ? `${span(Math.max(0, now - Date.parse(iso)))} ago` : "earlier");

/** When the next day is settled. While the host sleeps a due epoch waits for it to wake. */
function nextEpoch(feed: LiveFeed, now: number): string {
  if (!feed.nextEpochAt || !now) return "soon";
  const left = Date.parse(feed.nextEpochAt) - now;
  return left > 0 ? `in ${span(left)}` : "within minutes of the swarm waking";
}

const living = (f: LiveFeed) => f.agents.filter((a) => a.status !== "dead");
const everyone = (f: LiveFeed) => ({ alive: living(f).length, born: f.agents.filter((a) => a.parent).length, dead: f.agents.length - living(f).length });

function Status({ state, now }: { state: LiveState; now: number }) {
  const feed = "feed" in state ? state.feed : null;
  const on = state.kind === "ok";
  return (
    <p className="live-status" aria-live="polite">
      <span className={`live-dot${on ? " is-on" : ""}`} aria-hidden="true" />
      {on
        ? "Live. Read a moment ago and refreshed every 30 seconds."
        : state.kind === "offline"
          ? feed
            ? `The swarm is asleep or unreachable. This is how it stood ${ago(feed.updatedAt, now)}.`
            : "The swarm is asleep or unreachable. This page keeps trying."
          : feed
            ? `Waking the swarm, which takes about a minute. This is how it stood ${ago(feed.updatedAt, now)}.`
            : "Waking the swarm. It lives on a free host that sleeps when nobody is looking, so this can take a minute."}
    </p>
  );
}

export function LiveStrip() {
  const state = useLive();
  const now = useNow(30_000);
  if (!LIVE_FEED_URL) return null;
  const feed = "feed" in state ? state.feed : null;
  const n = feed && everyone(feed);
  const last = feed?.trades[0];
  return (
    <section className="wrap live-strip" aria-label="The live swarm">
      <h2>
        <Link href="/live/">Alive right now</Link>
      </h2>
      {feed && n ? (
        <p>
          <strong>{n.alive} agents</strong> are trading on real prices with pretend money.
          {n.born > 0 && ` ${n.born} ${n.born === 1 ? "was" : "were"} born here.`}
          {n.dead > 0 && ` ${n.dead} ${n.dead === 1 ? "has" : "have"} died.`}
          {last && ` ${last.name} ${tradeInWords(last.kind, fmtUsd(last.usd, { digits: 0 }), last.pair, last.venue)} ${ago(last.at, now)}.`} The next
          day of reckoning is {nextEpoch(feed, now)}.
        </p>
      ) : (
        <Status state={state} now={now} />
      )}
      <Link href="/live/" className="btn btn-quiet">
        Visit the live swarm
      </Link>
    </section>
  );
}

function AgentCard({ a, feed, now }: { a: LiveAgent; feed: LiveFeed; now: number }) {
  const parent = a.parent && feed.agents.find((x) => x.id === a.parent);
  const dead = a.status === "dead";
  return (
    <li className={`card${dead ? " is-dead" : ""}`} id={a.id}>
      <Specimen {...bodyOf({ id: a.id, task_type: a.task, chain: a.chain })} dead={dead} className="card-animal" />
      <h3>
        {dead && <span aria-label="dead">† </span>}
        {a.name}
      </h3>
      <p>
        {PLAIN[a.task].title} on {CHAIN_LABEL[a.chain]}
      </p>
      <p className={a.net < 0 ? "neg" : "pos"}>{fmtUsd(a.net, { sign: true })} since it began</p>
      <p className="dim">
        {dead
          ? `Died ${ago(a.died, now)}: ${causeInWords(a.cause)}.`
          : parent
            ? `Child of ${parent.name}, ${span(now ? now - Date.parse(a.born) : 0)} old.`
            : `A founder.`}
        {!dead && (a.funded ? " Old enough to breed." : " Still proving itself.")}
      </p>
    </li>
  );
}

export default function LivePanel() {
  const state = useLive();
  const now = useNow(15_000);
  if (!LIVE_FEED_URL) return <p className="wrap section">The live swarm is not connected to this copy of the site.</p>;
  const feed = "feed" in state ? state.feed : null;
  const n = feed && everyone(feed);
  const agents = feed ? [...feed.agents].sort((a, b) => Number(a.status === "dead") - Number(b.status === "dead") || b.net - a.net) : [];
  const last = feed?.epochs[feed.epochs.length - 1];
  return (
    <div className="wrap section live">
      <h1>The live swarm</h1>
      <p className="lede">
        These agents read real prices on Solana and Base and record the trades they would have made
        {feed?.notional ? ` with ${fmtUsd(feed.notional, { digits: 0 })} each` : ""}. The money is pretend, and the
        program cannot send a real transaction.
      </p>
      <Status state={state} now={now} />
      {!feed && (
        <p className="empty">
          While you wait, <Link href="/grow/">grow a swarm of your own</Link> in this browser, or read about{" "}
          <Link href="/#day-title">how a day goes</Link>.
        </p>
      )}
      {feed && n && (
        <>
          <dl className="ledger live-totals">
            <div><dt>alive</dt><dd>{n.alive}</dd></div>
            <div><dt>born here</dt><dd>{n.born}</dd></div>
            <div><dt>died</dt><dd>{n.dead}</dd></div>
            <div><dt>days settled</dt><dd>{last?.n ?? 0}</dd></div>
            <div><dt>profit of the whole swarm, pretend</dt><dd className={feed.net < 0 ? "neg" : "pos"}>{fmtUsd(feed.net, { sign: true })}</dd></div>
          </dl>
          <p className="live-next">
            Once a day the books close: losers die, and an agent that has done well may have a child. The next one is due{" "}
            <strong>{nextEpoch(feed, now)}</strong>.{" "}
            {feed.claude.strategists
              ? `Claude advises each agent${feed.claude.reviews ? " and reviews each newborn" : ""}, which has cost ${fmtUsd(feed.llmMonth)} this month.`
              : "No Claude key is connected at the moment, so the agents trade on their built-in rules, and the two checks that need Claude are skipped."}
          </p>

          <h2>Family tree</h2>
          {feed.epochs.length >= 2 ? (
            <Phylogeny key={feed.epochs.length} data={liveTree(feed)} base="" scale={1} unit="Day" onPick={(id) => document.getElementById(id)?.scrollIntoView({ block: "center" })} />
          ) : (
            <p className="empty">
              {feed.epochs.length === 0
                ? `The first day has not closed yet, so every agent here is a founder. The tree begins ${nextEpoch(feed, now)}.`
                : "One day has closed so far. The tree appears after the second."}
            </p>
          )}

          <h2>Every agent</h2>
          <ul className="cards">
            {agents.map((a) => <AgentCard key={a.id} a={a} feed={feed} now={now} />)}
          </ul>

          <div className="split">
            <section aria-labelledby="trades-title">
              <h2 id="trades-title">Latest pretend trades</h2>
              {feed.trades.length ? (
                <ol className="diary">
                  {feed.trades.map((t, i) => (
                    <li key={i}>
                      <span>
                        <i>{t.name}</i> {tradeInWords(t.kind, fmtUsd(t.usd, { digits: 0 }), t.pair, t.venue)}
                        {t.pnl !== 0 && <span className={t.pnl < 0 ? "neg" : "pos"}>, {t.pnl < 0 ? "losing" : "making"} {fmtUsd(Math.abs(t.pnl))}</span>}
                      </span>
                      <time dateTime={t.at} className="dim">{ago(t.at, now)}</time>
                    </li>
                  ))}
                </ol>
              ) : (
                <p className="empty">No trades yet.</p>
              )}
            </section>
            <section aria-labelledby="deaths-title">
              <h2 id="deaths-title">Lessons from the dead</h2>
              {feed.deaths.length ? (
                <ul className="diary">
                  {feed.deaths.map((d, i) => (
                    <li key={i}>
                      <span><i>† {d.name}</i>{d.net !== null && <span className="neg"> ({fmtUsd(d.net, { sign: true })})</span>}. {d.lesson}</span>
                      <time dateTime={d.at ?? undefined} className="dim">{ago(d.at, now)}</time>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="empty">Nobody has died yet. An agent dies after losing money several days in a row.</p>
              )}
            </section>
          </div>
        </>
      )}
    </div>
  );
}
