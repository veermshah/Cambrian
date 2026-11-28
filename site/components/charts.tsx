// Static SVG charts, rendered at build time. No client JavaScript: hover
// details come from <title> elements.
import type { AgentRecord, EpochRecord, RunBundle } from "@/lib/run-bundle";
import { REGIME_FILL, fmtDateShort, fmtUsd, lineageColor, pnlColor } from "@/lib/derive";

type Pt = [number, number];

function linear(d0: number, d1: number, r0: number, r1: number) {
  const span = d1 - d0 || 1;
  return (v: number) => r0 + ((v - d0) / span) * (r1 - r0);
}
function niceTicks(lo: number, hi: number, count = 4): number[] {
  const span = hi - lo || 1;
  const raw = span / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => span / s <= count + 0.5) ?? raw;
  const out: number[] = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) out.push(Math.round(v * 1e6) / 1e6);
  return out;
}
function path(points: Pt[]): string {
  return points.map(([x, y], i) => `${i ? "L" : "M"}${x.toFixed(1)} ${y.toFixed(1)}`).join(" ");
}

function EpochBands({ epochs, x, y0, y1 }: { epochs: EpochRecord[]; x: (e: number) => number; y0: number; y1: number }) {
  return (
    <g aria-hidden="true">
      {epochs.map((e) => (
        <rect key={e.epoch} x={x(e.epoch - 1)} y={y0} width={x(e.epoch) - x(e.epoch - 1) + 0.4} height={y1 - y0} fill={REGIME_FILL[e.regime]} />
      ))}
    </g>
  );
}

// ---------------------------------------------------------------- market

export function MarketChart({ bundle }: { bundle: RunBundle }) {
  const W = 1000, H = 300, ml = 46, mr = 16, mt = 18, mb = 34;
  const pts = bundle.market.points;
  if (!pts.length) return null;
  const t0 = Date.parse(pts[0].t), t1 = Date.parse(pts[pts.length - 1].t);
  const sol0 = pts[0].sol, eth0 = pts[0].eth;
  const solIdx = pts.map((p) => (p.sol / sol0) * 100);
  const ethIdx = pts.map((p) => (p.eth / eth0) * 100);
  const lo = Math.min(...solIdx, ...ethIdx), hi = Math.max(...solIdx, ...ethIdx);
  const x = linear(t0, t1, ml, W - mr);
  const y = linear(lo * 0.97, hi * 1.03, H - mb, mt);
  const ho = Date.parse(bundle.market.holdout_starts_at);
  const yt = niceTicks(lo * 0.97, hi * 1.03, 4);
  const days: number[] = [];
  const dayMs = 86400e3;
  const stepDays = Math.max(1, Math.round((t1 - t0) / dayMs / 6));
  for (let t = t0; t <= t1; t += stepDays * dayMs) days.push(t);
  return (
    <figure className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="SOL and ETH price, indexed to 100 at the start of the run, with market regimes shaded and the sealed holdout window hatched.">
        <defs>
          <pattern id="ho-hatch" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="7" stroke="var(--holdout-line)" strokeWidth="1.2" />
          </pattern>
        </defs>
        {bundle.market.regimes.map((r, i) => {
          const a = Math.max(t0, Date.parse(r.start)), b = Math.min(t1, Date.parse(r.end));
          if (b <= a) return null;
          return (
            <g key={i}>
              <rect x={x(a)} y={mt} width={x(b) - x(a)} height={H - mb - mt} fill={REGIME_FILL[r.label]}>
                <title>{`${r.label}: ${fmtDateShort(r.start)} to ${fmtDateShort(r.end)}`}</title>
              </rect>
              <text x={x(a) + 4} y={mt + 12} className="chart-note">{r.label}</text>
            </g>
          );
        })}
        {ho < t1 && (
          <g>
            <rect x={x(ho)} y={mt} width={x(t1) - x(ho)} height={H - mb - mt} fill="url(#ho-hatch)" />
            <line x1={x(ho)} x2={x(ho)} y1={mt - 6} y2={H - mb} className="holdout-edge" />
            <text x={x(ho) + 6} y={mt + 28} className="chart-note strong">Sealed holdout</text>
            <text x={x(ho) + 6} y={mt + 42} className="chart-note">never seen in evolution</text>
          </g>
        )}
        {yt.map((v) => (
          <g key={v}>
            <line x1={ml} x2={W - mr} y1={y(v)} y2={y(v)} className="grid" />
            <text x={ml - 8} y={y(v) + 4} className="axis" textAnchor="end">{v}</text>
          </g>
        ))}
        {days.map((t) => (
          <text key={t} x={x(t)} y={H - 12} className="axis" textAnchor="middle">{fmtDateShort(new Date(t).toISOString())}</text>
        ))}
        <path d={path(pts.map((p, i) => [x(Date.parse(p.t)), y(ethIdx[i])]))} className="series series-eth" />
        <path d={path(pts.map((p, i) => [x(Date.parse(p.t)), y(solIdx[i])]))} className="series series-sol" />
      </svg>
      <figcaption className="chart-legend">
        <span className="legend-item"><span className="swatch swatch-sol" />SOL</span>
        <span className="legend-item"><span className="swatch swatch-eth" />ETH</span>
        <span className="legend-item">Prices indexed to 100 at run start</span>
      </figcaption>
    </figure>
  );
}

// ---------------------------------------------------------------- small multiples per epoch

function EpochMini({
  epochs, title, values, kind, format, color, note,
}: {
  epochs: EpochRecord[];
  title: string;
  values: number[];
  kind: "line" | "bars";
  format: (v: number) => string;
  color: string;
  note?: string;
}) {
  const W = 320, H = 150, ml = 40, mr = 8, mt = 12, mb = 22;
  const N = epochs.length;
  const x = linear(0, N, ml, W - mr);
  const hi = Math.max(...values, 0) * 1.1 || 1;
  const lo = Math.min(0, ...values);
  const y = linear(lo, hi, H - mb, mt);
  const ticks = niceTicks(lo, hi, 3);
  return (
    <figure className="mini">
      <figcaption className="mini-title">
        {title}
        {note && <span className="dim"> {note}</span>}
      </figcaption>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`${title} per epoch`}>
        <EpochBands epochs={epochs} x={x} y0={mt} y1={H - mb} />
        {ticks.map((v) => (
          <g key={v}>
            <line x1={ml} x2={W - mr} y1={y(v)} y2={y(v)} className="grid" />
            <text x={ml - 6} y={y(v) + 4} className="axis" textAnchor="end">{format(v)}</text>
          </g>
        ))}
        {kind === "bars"
          ? epochs.map((e, i) => (
              <rect key={e.epoch} x={x(i) + 1} y={y(values[i])} width={Math.max(1, x(i + 1) - x(i) - 2)} height={Math.max(0, y(0) - y(values[i]))} fill={color}>
                <title>{`Epoch ${e.epoch}: ${format(values[i])}`}</title>
              </rect>
            ))
          : (
            <>
              <path d={path(epochs.map((_, i) => [x(i + 0.5), y(values[i])]))} fill="none" stroke={color} strokeWidth={2} />
              {epochs.map((e, i) => (
                <circle key={e.epoch} cx={x(i + 0.5)} cy={y(values[i])} r={6} fill="transparent">
                  <title>{`Epoch ${e.epoch}: ${format(values[i])}`}</title>
                </circle>
              ))}
            </>
          )}
        <text x={ml} y={H - 6} className="axis">1</text>
        <text x={W - mr} y={H - 6} className="axis" textAnchor="end">{N}</text>
      </svg>
    </figure>
  );
}

export function EpochMinis({ bundle }: { bundle: RunBundle }) {
  const ep = bundle.epochs;
  return (
    <div className="minis">
      <EpochMini epochs={ep} title="Living agents" values={ep.map((e) => e.alive)} kind="line" format={(v) => String(Math.round(v))} color="var(--bone)" />
      <EpochMini epochs={ep} title="Diversity" note="Gini-Simpson over niches" values={ep.map((e) => e.diversity)} kind="line" format={(v) => v.toFixed(2)} color="var(--violet)" />
      <EpochMini epochs={ep} title="LLM spend" note="per epoch" values={ep.map((e) => e.llm_cost_usd)} kind="bars" format={(v) => (v === 0 ? "$0" : v < 1 ? `$${v.toFixed(2)}` : v < 10 ? `$${v.toFixed(1)}` : `$${Math.round(v)}`)} color="var(--amber)" />
      <EpochMini epochs={ep} title="Population net P&L" note="cumulative" values={ep.map((e) => e.population_net_usd)} kind="line" format={(v) => fmtUsd(v, { digits: 0 })} color="var(--lagoon)" />
    </div>
  );
}

// ---------------------------------------------------------------- muller

export function MullerPlot({ bundle, base }: { bundle: RunBundle; base: string }) {
  const W = 1000, H = 300, ml = 40, mr = 150, mt = 12, mb = 26;
  const ep = bundle.epochs;
  const N = ep.length;
  const byId = new Map(bundle.agents.map((a) => [a.id, a]));
  const roots = bundle.agents.filter((a) => a.origin === "seed").map((a) => a.id);
  for (const e of ep) for (const k of Object.keys(e.lineage_share)) if (!roots.includes(k)) roots.push(k);
  const x = linear(0, N - 1, ml, W - mr);
  const y = linear(0, 1, H - mb, mt);
  // Stack lineages bottom-up, normalising each epoch so gaps never appear.
  const layers = roots.map((r) => ({ id: r, lo: [] as number[], hi: [] as number[] }));
  ep.forEach((e, i) => {
    const total = Object.values(e.lineage_share).reduce((s, v) => s + v, 0) || 1;
    let acc = 0;
    for (const L of layers) {
      const v = (e.lineage_share[L.id] ?? 0) / total;
      L.lo[i] = acc;
      acc += v;
      L.hi[i] = acc;
    }
  });
  const last = N - 1;
  return (
    <figure className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Muller plot: share of living agents descended from each seed lineage, per epoch.">
        {layers.map((L, idx) => {
          if (L.hi.every((v, i) => v - L.lo[i] < 1e-9)) return null;
          const top = L.hi.map((v, i) => [x(i), y(v)] as Pt);
          const bottom = L.lo.map((v, i) => [x(i), y(v)] as Pt).reverse();
          const d = `${path(top)} ${path(bottom).replace(/^M/, "L")} Z`;
          const share = L.hi[last] - L.lo[last];
          const name = byId.get(L.id)?.name ?? L.id;
          return (
            <g key={L.id}>
              <path d={d} fill={lineageColor(idx)} fillOpacity={0.72} stroke="var(--bg)" strokeWidth={0.75}>
                <title>{`${name} lineage`}</title>
              </path>
              {share > 0.03 && (
                <a href={`${base}/agents/${L.id}/`}>
                  <text x={W - mr + 8} y={y((L.hi[last] + L.lo[last]) / 2) + 4} className="muller-label" fill={lineageColor(idx)}>
                    {name} {Math.round(share * 100)}%
                  </text>
                </a>
              )}
            </g>
          );
        })}
        {[0, 0.5, 1].map((v) => (
          <text key={v} x={ml - 6} y={y(v) + 4} className="axis" textAnchor="end">{Math.round(v * 100)}%</text>
        ))}
        <text x={ml} y={H - 6} className="axis">epoch 1</text>
        <text x={W - mr} y={H - 6} className="axis" textAnchor="end">{N}</text>
      </svg>
      <figcaption className="chart-legend">
        <span className="legend-item">Each band is one seed&apos;s descendants as a share of the living population. Lineages that shrink to nothing went extinct.</span>
      </figcaption>
    </figure>
  );
}

// ---------------------------------------------------------------- equity

export function EquityChart({ agent, bundle }: { agent: AgentRecord; bundle: RunBundle }) {
  const W = 560, H = 200, ml = 56, mr = 14, mt = 14, mb = 26;
  const pts = agent.equity;
  if (pts.length < 1) return <p className="dim">No settled epochs yet.</p>;
  const start = pts[pts.length - 1].equity_usd - agent.net_pnl_usd;
  const N = bundle.run.epoch_count;
  const vals = pts.map((p) => p.equity_usd);
  const lo = Math.min(start, ...vals), hi = Math.max(start, ...vals);
  const pad = Math.max(2, (hi - lo) * 0.15);
  const x = linear(0, N, ml, W - mr);
  const y = linear(lo - pad, hi + pad, H - mb, mt);
  const seed = agent.origin === "seed";
  const series: Pt[] = [[x(seed ? agent.birth_epoch - 1 : agent.birth_epoch), y(start)], ...pts.map((p) => [x(p.epoch), y(p.equity_usd)] as Pt)];
  const ticks = niceTicks(lo - pad, hi + pad, 4);
  const lastPt = series[series.length - 1];
  return (
    <figure className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Equity of ${agent.name} by epoch, starting at ${fmtUsd(start)} and ending at ${fmtUsd(vals[vals.length - 1])}.`}>
        <EpochBands epochs={bundle.epochs} x={x} y0={mt} y1={H - mb} />
        {ticks.map((v) => (
          <g key={v}>
            <line x1={ml} x2={W - mr} y1={y(v)} y2={y(v)} className="grid" />
            <text x={ml - 6} y={y(v) + 4} className="axis" textAnchor="end">{fmtUsd(v, { digits: 0 })}</text>
          </g>
        ))}
        <line x1={ml} x2={W - mr} y1={y(start)} y2={y(start)} className="baseline" />
        <path d={path(series)} fill="none" stroke={pnlColor(agent.net_pnl_usd, Math.max(10, Math.abs(agent.net_pnl_usd)))} strokeWidth={2.25} />
        {pts.map((p) => (
          <circle key={p.epoch} cx={x(p.epoch)} cy={y(p.equity_usd)} r={7} fill="transparent">
            <title>{`Epoch ${p.epoch}: ${fmtUsd(p.equity_usd)}`}</title>
          </circle>
        ))}
        {agent.death_epoch && (
          <text x={lastPt[0] + 4} y={lastPt[1] + 5} className="dagger big">†</text>
        )}
        <text x={ml} y={H - 6} className="axis">epoch 1</text>
        <text x={W - mr} y={H - 6} className="axis" textAnchor="end">{N}</text>
      </svg>
    </figure>
  );
}

// ---------------------------------------------------------------- holdout

export function HoldoutChart({ bundle }: { bundle: RunBundle }) {
  const h = bundle.holdout;
  const W = 900, H = 230, ml = 150, mr = 30, mt = 20, mb = 34;
  const all = [...h.evolved.map((e) => e.net_pnl_usd), ...h.seeds.map((s) => s.net_pnl_usd), h.buy_and_hold_usd, 0];
  const lo = Math.min(...all), hi = Math.max(...all);
  const pad = (hi - lo) * 0.08 || 5;
  const x = linear(lo - pad, hi + pad, ml, W - mr);
  const rows = [
    { key: "evolved", label: "Evolved population", items: h.evolved, mean: h.evolved_mean_usd, cls: "dot-evolved" },
    { key: "seeds", label: "Seed generation", items: h.seeds, mean: h.seeds_mean_usd, cls: "dot-seed" },
  ];
  const rowY = (i: number) => mt + 30 + i * 62;
  const ticks = niceTicks(lo - pad, hi + pad, 6);
  const names = new Map(bundle.agents.map((a) => [a.id, a.name]));
  // Deterministic jitter so overlapping dots stay readable.
  const jitter = (id: string) => {
    let s = 0;
    for (const c of id) s = (s * 31 + c.charCodeAt(0)) % 997;
    return (s / 997 - 0.5) * 22;
  };
  return (
    <figure className="chart holdout-chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Held-out net P&L per agent. Evolved mean ${fmtUsd(h.evolved_mean_usd)}, seed mean ${fmtUsd(h.seeds_mean_usd)}, buy and hold ${fmtUsd(h.buy_and_hold_usd)}.`}>
        {ticks.map((v) => (
          <g key={v}>
            <line x1={x(v)} x2={x(v)} y1={mt} y2={H - mb} className={v === 0 ? "baseline" : "grid"} />
            <text x={x(v)} y={H - 12} className="axis" textAnchor="middle">{fmtUsd(v, { digits: 0 })}</text>
          </g>
        ))}
        {rows.map((r, i) => (
          <g key={r.key}>
            <text x={ml - 14} y={rowY(i) + 4} className="row-label" textAnchor="end">{r.label}</text>
            {r.items.map((it) => (
              <circle key={it.agent_id} cx={x(it.net_pnl_usd)} cy={rowY(i) + jitter(it.agent_id)} r={5} className={r.cls}>
                <title>{`${names.get(it.agent_id) ?? it.agent_id}: ${fmtUsd(it.net_pnl_usd, { sign: true })}, ${it.trades} trades`}</title>
              </circle>
            ))}
            <line x1={x(r.mean)} x2={x(r.mean)} y1={rowY(i) - 20} y2={rowY(i) + 20} className={`mean-tick ${r.cls}`} />
            <text x={x(r.mean)} y={rowY(i) - 24} className="mean-label" textAnchor="middle">mean {fmtUsd(r.mean, { sign: true })}</text>
          </g>
        ))}
        <g>
          <line x1={x(h.buy_and_hold_usd)} x2={x(h.buy_and_hold_usd)} y1={mt} y2={H - mb} className="hold-line" />
          <text x={x(h.buy_and_hold_usd) + 6} y={H - mb - 6} className="chart-note strong">buy and hold {fmtUsd(h.buy_and_hold_usd, { sign: true })}</text>
        </g>
      </svg>
    </figure>
  );
}
