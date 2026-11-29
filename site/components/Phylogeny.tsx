"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { TreeData, TreeAgent } from "@/lib/phylo";
import { relatives } from "@/lib/phylo";
import { CHAIN_LABEL, TASK_LABEL, fmtUsd, modelLabel, pnlColor, REGIME_FILL } from "@/lib/derive";

interface Props {
  data: TreeData;
  base: string;
  scale: number;
  variant?: "hero" | "full";
  autoplay?: boolean;
}

const W = 1100;

export default function Phylogeny({ data, base, scale, variant = "full", autoplay = false }: Props) {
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
          {playing ? "Pause" : epoch >= N ? "Replay evolution" : "Play"}
        </button>
        <label className="scrub">
          <span className="visually-hidden">Epoch</span>
          <input
            type="range"
            min={1}
            max={N}
            value={epoch}
            onChange={(e) => {
              setPlaying(false);
              setEpoch(Number(e.target.value));
            }}
            aria-valuetext={`Epoch ${epoch} of ${N}`}
          />
        </label>
        <p className="phylo-readout" aria-live={playing ? "off" : "polite"}>
          <span className="readout-epoch">Epoch {epoch}<span className="dim"> of {N}</span></span>
          <span className={`regime-chip regime-${regimeName}`}>{regimeName}</span>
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
            over {N} epochs. Select any line to open that agent.
          </span>
        )}
        {epoch === 1 && !diedNow.length && !bornNow.length && (
          <span className="dim">{data.agents.filter((a) => a.origin === "seed").length} hand-written seed agents start trading</span>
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
            <defs>
              <pattern id={`hatch-${variant}`} width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
                <line x1="0" y1="0" x2="0" y2="6" stroke="var(--line)" strokeWidth="1" />
              </pattern>
            </defs>

            {/* strata: one band per epoch, coloured by market regime */}
            {data.epochs.map((e) => (
              <rect
                key={`band-${e.epoch}`}
                x={x(e.epoch - 1)}
                y={top - 6}
                width={x(e.epoch) - x(e.epoch - 1) + 0.5}
                height={H - top - 2}
                fill={REGIME_FILL[e.regime] ?? "transparent"}
                opacity={e.epoch <= epoch ? 1 : 0.35}
              />
            ))}
            {data.epochs.map((e) => (
              <rect
                key={`strip-${e.epoch}`}
                x={x(e.epoch - 1)}
                y={hero ? 6 : 10}
                width={x(e.epoch) - x(e.epoch - 1) - 1}
                height={4}
                className={`strip strip-${e.regime}`}
              />
            ))}
            {ticks.map((t) => (
              <g key={`tick-${t}`}>
                <line x1={x(t)} x2={x(t)} y1={top - 8} y2={H - 6} className="grid" />
                <text x={x(t)} y={hero ? 26 : 32} className="axis" textAnchor="middle">
                  {t}
                </text>
              </g>
            ))}
            <text x={x(0)} y={hero ? 26 : 32} className="axis" textAnchor="start">
              epoch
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
              const href = `${base}/agents/${a.id}/`;
              return (
                <a
                  key={a.id}
                  href={href}
                  className={`life${deadNow ? " is-dead" : ""}${isHover ? " is-hover" : ""}${a.born === epoch && a.origin !== "seed" ? " is-new" : ""}${a.died === epoch ? " is-dying" : ""}`}
                  style={{ opacity: dim ? 0.18 : 1 }}
                  aria-label={`${a.name}, ${TASK_LABEL[a.task]} on ${CHAIN_LABEL[a.chain]}, ${modelLabel(a.model)}, net ${fmtUsd(a.net)}${a.died ? `, died in epoch ${a.died}` : ""}`}
                  onMouseEnter={() => setHover(a.id)}
                  onFocus={() => setHover(a.id)}
                  onBlur={() => setHover(null)}
                >
                  <rect x={s - 4} y={yy - rowH / 2} width={Math.max(8, endX - s) + labelPad - 10} height={rowH} className="hit" />
                  {segs.map(([e, n], i) => {
                    const x0 = i === 0 ? s : x(segs[i - 1][0]);
                    return (
                      <line
                        key={e}
                        x1={x0}
                        x2={x(e)}
                        y1={yy}
                        y2={yy}
                        stroke={pnlColor(n, scale)}
                        strokeWidth={isHover ? (hero ? 4 : 5) : hero ? 2.5 : 3.25}
                        strokeLinecap="butt"
                      />
                    );
                  })}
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
                Generation {hovered.gen}, {hovered.origin === "seed" ? "seed" : `born by ${hovered.origin} in epoch ${hovered.born}`}
              </span>
              {hovered.summary && <span className="tip-summary">{hovered.summary}</span>}
              <span className={hovered.net >= 0 ? "pos" : "neg"}>Net {fmtUsd(hovered.net, { sign: true })} after its own LLM costs</span>
              {hovered.died && <span className="tip-dead">† Died in epoch {hovered.died}{hovered.cause ? `: ${hovered.cause}` : ""}</span>}
            </div>
          )}
        </div>
      </div>
      <PhyloLegend scale={scale} />
    </figure>
  );
}

function PhyloLegend({ scale }: { scale: number }) {
  const stops = [-1, -0.5, 0, 0.5, 1];
  return (
    <figcaption className="phylo-legend">
      <span className="legend-item">
        <span className="legend-ramp" aria-hidden="true">
          {stops.map((s) => (
            <span key={s} style={{ background: pnlColor(s * scale, scale) }} />
          ))}
        </span>
        Line colour is cumulative net P&amp;L, {fmtUsd(-scale, { digits: 0 })} to {fmtUsd(scale, { sign: true, digits: 0 })}
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><rect x="4" y="4" width="6" height="6" className="mark" /></svg>Seed
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><circle cx="7" cy="7" r="3.2" className="mark" /></svg>Mutation
      </span>
      <span className="legend-item">
        <svg width="14" height="14" aria-hidden="true"><path d="M 7 3 L 11 7 L 7 11 L 3 7 Z" className="mark mark-cross" /></svg>Crossover
      </span>
      <span className="legend-item">
        <svg width="26" height="14" aria-hidden="true"><path d="M 2 7 L 24 7" className="link-cross" /></svg>Link to second parent
      </span>
      <span className="legend-item">
        <svg width="14" height="16" aria-hidden="true"><path d="M 7 2 V 14 M 3.5 5.5 H 10.5" className="dagger-mark" /></svg>Died
      </span>
    </figcaption>
  );
}

/** Long generated names would run off the right edge; the full name is in the tooltip and aria-label. */
function clip(s: string, n: number): string {
  return s.length > n ? `${s.slice(0, n - 1)}…` : s;
}
