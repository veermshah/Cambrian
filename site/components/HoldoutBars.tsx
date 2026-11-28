import type { RunBundle } from "@/lib/run-bundle";
import { fmtUsd } from "@/lib/derive";

export function HoldoutBars({ bundle }: { bundle: RunBundle }) {
  const h = bundle.holdout;
  const rows = [
    { label: "Evolved population", sub: `mean of ${h.evolved.length} agents`, v: h.evolved_mean_usd, cls: "bar-evolved" },
    { label: "Seed generation", sub: `mean of ${h.seeds.length} agents, unmodified`, v: h.seeds_mean_usd, cls: "bar-seed" },
    { label: "Buy and hold", sub: "50/50 SOL and ETH, same capital", v: h.buy_and_hold_usd, cls: "bar-hold" },
  ];
  const max = Math.max(1, ...rows.map((r) => Math.abs(r.v)));
  return (
    <div className="hbars" role="table" aria-label="Held-out net P&L per agent">
      {rows.map((r) => {
        const w = (Math.abs(r.v) / max) * 50;
        return (
          <div className="hbar" role="row" key={r.label}>
            <div className="hbar-label" role="rowheader">
              {r.label}
              <span className="dim">{r.sub}</span>
            </div>
            <div className="hbar-track" role="cell">
              <span className="hbar-zero" aria-hidden="true" />
              <span
                className={`hbar-fill ${r.cls}`}
                style={r.v >= 0 ? { left: "50%", width: `${w}%` } : { left: `${50 - w}%`, width: `${w}%` }}
                aria-hidden="true"
              />
            </div>
            <div className={`hbar-value ${r.v >= 0 ? "pos" : "neg"}`} role="cell">
              {fmtUsd(r.v, { sign: true })}
            </div>
          </div>
        );
      })}
      <p className="hbar-foot dim">
        Net P&amp;L per agent over the sealed window, after LLM costs.
      </p>
    </div>
  );
}
