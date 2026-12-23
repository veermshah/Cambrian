"use client";

import { causeInWords } from "@/lib/plain";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { TreeData, TreeAgent } from "@/lib/phylo";
import { relatives } from "@/lib/phylo";
import { CHAIN_LABEL, TASK_LABEL, fmtUsd, modelLabel, pnlColor } from "@/lib/derive";

interface Props {
  data: TreeData;
  base: string;
  scale: number;
  variant?: "hero" | "full";
  autoplay?: boolean;
  /** Called instead of opening an agent's page, for runs that have no pages. */
  onPick?: (id: string) => void;
  /** What one column is called. */
  unit?: string;
}

const W = 1100;

export default function Phylogeny({ data, base, scale, variant = "full", autoplay = false, onPick, unit = "Epoch" }: Props) {
  const N = data.epochCount;
  const hero = variant === "hero";
  const rowH = hero ? 14 : 21;
  const top = hero ? 34 : 44;
  const ml = 14;
  const labelPad = hero ? 170 : 200;
  const plotW = W - ml - labelPad;
  const nRows = data.agents.length;
  const H = top + nRows * rowH + 14;
  const x = useCallback((e: number) => ml + (e / N) * plotW, [N, plotW]);

  const [epoch, setEpoch] = useState(N);
  const [playing, setPlaying] = useState(false);
  // While pending, the server-rendered tree is hidden (CSS, motion-allowed only)
  // so the autoplay starts from an empty tree instead of flashing the end state.
  const [pending, setPending] = useState(autoplay);
  const [hover, setHover] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Autoplay once on mount, unless the reader prefers reduced motion.
  useEffect(() => {
    if (!autoplay) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduce) {
      setPending(false);
      return;
    }
    setEpoch(1);
    setPending(false);
    const t = setTimeout(() => setPlaying(true), 450);
    return () => clearTimeout(t);
  }, [autoplay]);

  // Epochs where something died get a longer beat so the dagger registers.
  const deathEpochs = useMemo(() => new Set(data.agents.filter((a) => a.died !== null).map((a) => a.died as number)), [data.agents]);
  useEffect(() => {
    if (!playing) return;
    if (epoch >= N) {
      setPlaying(false);
      return;
    }
    const hold = deathEpochs.has(epoch) ? 700 : hero ? 180 : 300;
    timer.current = setTimeout(() => setEpoch((e) => Math.min(N, e + 1)), hold);
    return () => {
      if (timer.current) clearTimeout(timer.current);
    };
  }, [playing, epoch, N, deathEpochs, hero]);

  const lit = useMemo(() => (hover ? relatives(hover, data.agents) : null), [hover, data.agents]);
  const byId = useMemo(() => new Map(data.agents.map((a) => [a.id, a])), [data.agents]);
  const ep = data.epochs.find((e) => e.epoch === epoch);
  const hovered = hover ? byId.get(hover) : null;

  // In the hero, rows close up around the agents born so far, so the tree
  // grows downward from the top as the replay runs. The order is the same as
  // the full layout, so links still never cross. The full tree keeps fixed rows.
  const rowOf = useMemo(() => {
    if (!hero) return data.rows;
    const shown = data.agents.filter((a) => a.born <= epoch).sort((p, q) => data.rows[p.id] - data.rows[q.id]);
    const out: Record<string, number> = {};
    shown.forEach((a, i) => (out[a.id] = i));
    return out;
  }, [hero, data.agents, data.rows, epoch]);
  const y = (id: string) => top + (rowOf[id] ?? data.rows[id]) * rowH + rowH / 2;
  const startX = (a: TreeAgent) => (a.origin === "seed" ? x(a.born - 1) : x(a.born));
  const visible = (a: TreeAgent) => a.born <= epoch;
  const netAt = (a: TreeAgent, e: number) => {
    let v = 0;
    for (const [pe, n] of a.track) if (pe <= e) v = n;
    return v;
  };

  const ticks: number[] = [];
  const step = N > 40 ? 10 : 5;
  for (let e = step; e <= N; e += step) ticks.push(e);

  const togglePlay = () => {
    if (playing) setPlaying(false);
    else {
      if (epoch >= N) setEpoch(1);
      setPlaying(true);
    }
  };

  const regimeName = ep?.regime ?? "";

  const bornNow = data.agents.filter((a) => a.born === epoch && a.origin !== "seed");
  const diedNow = data.agents.filter((a) => a.died === epoch);
  const aliveNow = data.agents.filter((a) => a.born <= epoch && (a.died === null || a.died > epoch)).length;

  return (
    <figure className={`phylo phylo-${variant}`}>
      <div className="phylo-controls">
        <button type="button" className="btn" onClick={togglePlay} aria-pressed={playing}>
          {playing ? "Pause" : epoch >= N ? "Replay" : "Play"}
        </button>
        <label className="scrub">
          <span className="visually-hidden">{unit}</span>
          <input
            type="range"
            min={1}
            max={N}
            value={epoch}
            onChange={(e) => {
              setPlaying(false);
              setEpoch(Number(e.target.value));
            }}
            aria-valuetext={`${unit} ${epoch} of ${N}`}
          />
        </label>
        <p className="phylo-readout" aria-live={playing ? "off" : "polite"}>
          <span className="readout-epoch">{unit} {epoch}<span className="dim"> of {N}</span></span>
          {regimeName && <span className={`regime-chip regime-${regimeName}`}>{regimeName} market</span>}
          <span>{aliveNow} alive</span>
          {bornNow.length > 0 && <span className="pos">{bornNow.length} born</span>}
          {diedNow.length > 0 && <span className="neg">{diedNow.length} died</span>}
        </p>
      </div>

      <p className="phylo-ticker" aria-hidden={playing ? "true" : undefined}>
        {diedNow.map((a) => (
          <span key={a.id} className="tick-death">
            <svg width="10" height="12" aria-hidden="true"><path d="M 5 1 V 11 M 2 4 H 8" className="dagger-mark" /></svg>
            {a.name} died
          </span>
        ))}
        {bornNow.map((a) => (
          <span key={a.id} className="tick-birth">
            {a.name} born by {a.origin}
          </span>
        ))}
        {epoch === N && !playing && (
          <span className="dim">
            {data.agents.filter((a) => a.origin !== "seed").length} born, {data.agents.filter((a) => a.died !== null).length} died
            in {N} {unit.toLowerCase()}s. Select any line to meet that agent.
          </span>
        )}
        {epoch === 1 && !diedNow.length && !bornNow.length && (
          <span className="dim">{data.agents.filter((a) => a.origin === "seed").length} founders start trading</span>
        )}
      </p>

      <div className="phylo-scroll">
        <div className={`phylo-canvas${pending ? " is-pending" : ""}`}>
          <svg
            viewBox={`0 0 ${W} ${H}`}
            role="img"
            aria-label={`Family tree of ${nRows} agents over ${N} epochs. Each horizontal line is one agent's life; vertical links connect parent to child.`}
            onMouseLeave={() => setHover(null)}
          >
            {/* the tide: time comes in from the left */}
            <path d={tidePath(x(0) - 6, x(epoch), top - 6, H - 6)} className="tide" />
            {ticks.map((t) => (
              <g key={`tick-${t}`}>
                <line x1={x(t)} x2={x(t)} y1={top - 8} y2={H - 6} className="grid" />
                <text x={x(t)} y={hero ? 26 : 32} className="axis" textAnchor="middle">
                  {t}
                </text>
              </g>
            ))}
            <text x={x(0) - 6} y={hero ? 26 : 32} className="axis" textAnchor="start">
              {unit.toLowerCase()}
            </text>

            {/* parent to child connectors */}
            {data.agents.filter(visible).map((a) => {
              if (!a.parent || data.rows[a.parent] === undefined) return null;
              const bx = x(a.born);
              const yp = y(a.parent);
              const yc = y(a.id);
              const r = Math.min(5, Math.abs(yc - yp) / 2);
              const dim = lit && !(lit.has(a.id) && lit.has(a.parent));
              return (
                <path
                  key={`link-${a.id}`}
                  d={`M ${bx} ${yp} L ${bx} ${yc - r} Q ${bx} ${yc} ${bx + r} ${yc}`}
                  className="link"
                  opacity={dim ? 0.15 : 1}
                />
              );
            })}
            {data.agents.filter(visible).map((a) => {
              if (!a.second || data.rows[a.second] === undefined) return null;
              const bx = x(a.born);
              const ys = y(a.second);
              const yc = y(a.id);
              const bend = Math.min(60, 14 + Math.abs(yc - ys) * 0.12);
              const dim = lit && !(lit.has(a.id) && lit.has(a.second));
              return (
                <path
                  key={`x-${a.id}`}
                  d={`M ${bx} ${ys} C ${bx - bend} ${ys}, ${bx - bend} ${yc}, ${bx} ${yc}`}
                  className="link-cross"
                  opacity={dim ? 0.12 : 0.9}
                />
              );
            })}

            {/* lifelines */}
            {data.agents.filter(visible).map((a) => {
              const yy = y(a.id);
              const s = startX(a);
              const lastEpoch = Math.min(a.died ?? N, epoch);
              const deadNow = a.died !== null && a.died <= epoch;
              const segs = a.track.filter(([e]) => e <= lastEpoch);
              const endX = segs.length ? x(segs[segs.length - 1][0]) : s;
              const dim = lit && !lit.has(a.id);
              const isHover = hover === a.id;
              const netNow = netAt(a, epoch);
              const href = onPick ? `#${a.id}` : `${base}/agents/${a.id}/`;
              return (
                <a
                  key={a.id}
                  href={href}
                  className={`life${deadNow ? " is-dead" : ""}${isHover ? " is-hover" : ""}${a.born === epoch && a.origin !== "seed" ? " is-new" : ""}${a.died === epoch ? " is-dying" : ""}`}
                  style={{ opacity: dim ? 0.18 : 1 }}
                  aria-label={`${a.name}, ${TASK_LABEL[a.task]} on ${CHAIN_LABEL[a.chain]}, ${modelLabel(a.model)}, net ${fmtUsd(a.net)}${a.died ? `, died in epoch ${a.died}` : ""}`}
                  onClick={
                    onPick &&
                    ((e) => {
                      e.preventDefault();
                      onPick(a.id);
                    })
                  }
                  onMouseEnter={() => setHover(a.id)}
                  onFocus={() => setHover(a.id)}
                  onBlur={() => setHover(null)}
                >
                  <rect x={s - 4} y={yy - rowH / 2} width={Math.max(8, endX - s) + labelPad - 10} height={rowH} className="hit" />
                  <line x1={s} x2={endX} y1={yy + 1.2} y2={yy + 1.2} className={`wash wash-${a.chain}`} strokeWidth={isHover ? 7 : hero ? 3.4 : 5} />
                  <line x1={s} x2={endX} y1={yy} y2={yy} className="thread" strokeWidth={isHover ? 2 : 1.3} />
                  {a.origin === "seed" && <rect x={s - 3} y={yy - 3} width={6} height={6} className="mark" />}
                  {a.origin === "mutation" && <circle cx={s} cy={yy} r={hero ? 2.6 : 3.2} className="mark" />}
                  {a.origin === "crossover" && (
                    <path d={`M ${s} ${yy - 4} L ${s + 4} ${yy} L ${s} ${yy + 4} L ${s - 4} ${yy} Z`} className="mark mark-cross" />
                  )}
                  {deadNow && (
                    <path
                      d={`M ${endX + 6} ${yy - 6} V ${yy + 6} M ${endX + 2.5} ${yy - 2.5} H ${endX + 9.5}`}
                      className="dagger-mark"
                      aria-hidden="true"
                    />
                  )}
                  {!deadNow && a.status === "paused" && epoch >= N && <circle cx={endX + 5} cy={yy} r={3} className="paused-mark" />}
                  <text x={endX + (deadNow ? 14 : a.status === "paused" && epoch >= N ? 14 : 9)} y={yy + 4} className="life-label">
                    {clip(a.name, hero ? 22 : 28)}
                    {!hero && (
                      <tspan className="life-net" dx={6} fill={pnlColor(netNow, scale)}>
                        {fmtUsd(netNow, { sign: true, digits: 0 })}
                      </tspan>
                    )}
                  </text>
                </a>
              );
            })}
            {epoch < N && <line x1={x(epoch)} x2={x(epoch)} y1={top - 8} y2={H - 4} className="cursor" />}
          </svg>
          {hovered && (
            <div
              className="phylo-tip"
              style={{
                left: `${(Math.min(startX(hovered) + 40, W - 280) / W) * 100}%`,
                // Flip above the line near the bottom so the scroll box doesn't clip it.
                ...(y(hovered.id) > H * 0.55
                  ? { bottom: `${((H - y(hovered.id) + 14) / H) * 100}%` }
                  : { top: `${((y(hovered.id) + 14) / H) * 100}%` }),
              }}
              role="status"
            >
              <strong>{hovered.name}</strong>
              <span className="tip-meta">
                {TASK_LABEL[hovered.task]}, {CHAIN_LABEL[hovered.chain]}, {modelLabel(hovered.model)}
              </span>
              <span className="tip-meta">
                Generation {hovered.gen}, {hovered.origin === "seed" ? "founder" : `born by ${hovered.origin} on ${unit.toLowerCase()} ${hovered.born}`}
              </span>
              {hovered.summary && <span className="tip-summary">{hovered.summary}</span>}
              <span className={hovered.net >= 0 ? "pos" : "neg"}>Net {fmtUsd(hovered.net, { sign: true })} after its own costs</span>
              {hovered.died && <span className="tip-dead">† Died on {unit.toLowerCase()} {hovered.died}{hovered.cause ? `: it ${causeInWords(hovered.cause)}` : ""}</span>}
            </div>
          )}
        </div>
      </div>
      <PhyloLegend paused={data.agents.some((a) => a.status === "paused")} />
    </figure>
  );
}

function PhyloLegend({ paused }: { paused: boolean }) {
  return (
    <figcaption className="phylo-legend">
      <span className="legend-item">
        <svg width="26" height="14" aria-hidden="true"><path d="M 2 8 H 24" className="wash wash-solana" strokeWidth="5" /><path d="M 2 7 H 24" className="thread" strokeWidth="1.3" /></svg>
        Trades on Solana
      </span>
      <span className="legend-item">
        <svg width="26" height="14" aria-hidden="true"><path d="M 2 8 H 24" className="wash wash-base" strokeWidth="5" /><path d="M 2 7 H 24" className="thread" strokeWidth="1.3" /></svg>
        Trades on Base
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><rect x="4" y="4" width="6" height="6" className="mark" /></svg>Founder
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><circle cx="7" cy="7" r="3.2" className="mark" /></svg>Child of one parent
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><path d="M 7 3 L 11 7 L 7 11 L 3 7 Z" className="mark mark-cross" /></svg>Child of two parents
      </span>
      <span className="legend-item">
        <svg width="26" height="14" aria-hidden="true"><path d="M 2 7 L 24 7" className="link-cross" /></svg>Link to second parent
      </span>
      <span className="legend-item">
        <svg width="14" height="16" aria-hidden="true"><path d="M 7 2 V 14 M 3.5 5.5 H 10.5" className="dagger-mark" /></svg>Died
      </span>
      {paused && (
        <span className="legend-item">
          <svg width="14" height="14" aria-hidden="true"><circle cx="7" cy="7" r="3" className="paused-mark" /></svg>Resting at the end
        </span>
      )}
    </figcaption>
  );
}

/** A wash from x0 to x1 whose leading edge is ragged, like water on sand. */
function tidePath(x0: number, x1: number, y0: number, y1: number): string {
  const n = Math.max(4, Math.round((y1 - y0) / 16));
  let d = `M ${x0} ${y0} L ${x1} ${y0}`;
  for (let i = 1; i <= n; i++) {
    const y = y0 + ((y1 - y0) * i) / n;
    const edge = (k: number) => x1 + 3.2 * Math.sin(k * 1.9) + 2 * Math.sin(k * 4.3 + 1);
    d += ` Q ${(edge(i - 0.5) + 3).toFixed(1)} ${(y - (y1 - y0) / n / 2).toFixed(1)} ${edge(i).toFixed(1)} ${y.toFixed(1)}`;
  }
  return `${d} L ${x0} ${y1} Z`;
}

/** Long generated names would run off the right edge; the full name is in the tooltip and aria-label. */
function clip(s: string, n: number): string {
  return s.length > n ? `${s.slice(0, n - 1)}…` : s;
}
