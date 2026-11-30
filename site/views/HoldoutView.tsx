import Link from "next/link";
import type { RunBundle } from "@/lib/run-bundle";
import { fmtDate, fmtPct, fmtUsd, isSampleRun } from "@/lib/derive";
import { HoldoutChart } from "@/components/charts";
import { HoldoutBars } from "@/components/HoldoutBars";
import RunHeader from "@/components/RunHeader";

function stats(xs: number[]) {
  const n = xs.length;
  const mean = n ? xs.reduce((s, x) => s + x, 0) / n : 0;
  const sorted = [...xs].sort((a, b) => a - b);
  const median = n ? (n % 2 ? sorted[(n - 1) / 2] : (sorted[n / 2 - 1] + sorted[n / 2]) / 2) : 0;
  const variance = n > 1 ? xs.reduce((s, x) => s + (x - mean) ** 2, 0) / (n - 1) : 0;
  return { n, mean, median, sd: Math.sqrt(variance), profitable: n ? xs.filter((x) => x > 0).length / n : 0 };
}

export default function HoldoutView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const h = bundle.holdout;
  const ev = stats(h.evolved.map((x) => x.net_pnl_usd));
  const sd = stats(h.seeds.map((x) => x.net_pnl_usd));
  const se = Math.sqrt((ev.n ? ev.sd ** 2 / ev.n : 0) + (sd.n ? sd.sd ** 2 / sd.n : 0));
  const welch = se > 0 ? (ev.mean - sd.mean) / se : 0;
  const names = new Map(bundle.agents.map((a) => [a.id, a.name]));
  const sample = isSampleRun(bundle);
  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="wrap section">
        <h1>Held-out test</h1>
        <p className="section-lede">
          A population that evolves on a market can simply memorise it. To check, the last stretch of market data,{" "}
          {fmtDate(h.start)} to {fmtDate(h.end)}, was sealed before the run started. When evolution ended, the
          surviving agents and the original seed generation each traded that window exactly once, with the same starting
          capital, and nothing was tuned on the result.
        </p>
        <div className="split">
          <HoldoutBars bundle={bundle} />
          <dl className="stat-table">
            <div><dt>Evolved agents</dt><dd>{ev.n}</dd></div>
            <div><dt>Seed agents</dt><dd>{sd.n}</dd></div>
            <div><dt>Median, evolved</dt><dd>{fmtUsd(ev.median, { sign: true })}</dd></div>
            <div><dt>Median, seeds</dt><dd>{fmtUsd(sd.median, { sign: true })}</dd></div>
            <div><dt>Profitable, evolved</dt><dd>{fmtPct(ev.profitable)}</dd></div>
            <div><dt>Profitable, seeds</dt><dd>{fmtPct(sd.profitable)}</dd></div>
            <div><dt>Difference in means</dt><dd>{fmtUsd(ev.mean - sd.mean, { sign: true })}</dd></div>
            <div><dt>Welch t statistic</dt><dd>{welch.toFixed(2)}</dd></div>
          </dl>
        </div>
        <h2>Every agent on the unseen window</h2>
        <HoldoutChart bundle={bundle} />
        <div className="caption-block">
          <h3>How to read this honestly</h3>
          <ul>
            {sample && (
              <li>
                <strong>These numbers are generated sample data</strong>, produced by a layout script with no trading
                and no Claude calls. They say nothing about how Cambrian performs.
              </li>
            )}
            <li>
              The market here is {bundle.run.mode === "devnet" ? "a live devnet" : "simulated"} ({bundle.run.market_source}).
              {bundle.run.mode !== "devnet" && " Results on a simulated market do not carry over to real markets."}
            </li>
            <li>
              One held-out window is one draw. With {ev.n} evolved and {sd.n} seed agents, a Welch t of{" "}
              {welch.toFixed(2)} is a rough guide to separation, not a significance test you should trade on.
            </li>
            <li>
              Buy and hold is shown for scale: a passive 50/50 SOL and ETH position with the same capital as one agent.
            </li>
          </ul>
        </div>
        <div className="split two-lists">
          <div>
            <h3>Evolved population</h3>
            <ol className="mini-list">
              {[...h.evolved].sort((a, b) => b.net_pnl_usd - a.net_pnl_usd).map((x) => (
                <li key={x.agent_id}>
                  <Link href={`${base}/agents/${x.agent_id}/`}>{names.get(x.agent_id) ?? x.agent_id}</Link>
                  <span className={x.net_pnl_usd >= 0 ? "pos" : "neg"}>{fmtUsd(x.net_pnl_usd, { sign: true })}</span>
                </li>
              ))}
            </ol>
          </div>
          <div>
            <h3>Seed generation</h3>
            <ol className="mini-list">
              {[...h.seeds].sort((a, b) => b.net_pnl_usd - a.net_pnl_usd).map((x) => (
                <li key={x.agent_id}>
                  <Link href={`${base}/agents/${x.agent_id}/`}>{names.get(x.agent_id) ?? x.agent_id}</Link>
                  <span className={x.net_pnl_usd >= 0 ? "pos" : "neg"}>{fmtUsd(x.net_pnl_usd, { sign: true })}</span>
                </li>
              ))}
            </ol>
          </div>
        </div>
      </section>
    </>
  );
}
