"use client";

import { useState } from "react";
import { CHAIN_LABEL, TASK_LABEL, fmtUsd, modelLabel, pnlColor } from "@/lib/derive";
import type { ArchiveSnapshot, ChainName, TaskType } from "@/lib/run-bundle";

interface Props {
  snapshots: ArchiveSnapshot[];
  names: Record<string, { name: string; dead_by: number | null }>;
  models: string[];
  tasks: TaskType[];
  chains: ChainName[];
  base: string;
  scale: number;
}

export default function ArchiveExplorer({ snapshots, names, models, tasks, chains, base, scale }: Props) {
  const last = snapshots.length - 1;
  const [idx, setIdx] = useState(last);
  const snap = snapshots[idx];
  if (!snap) return <p className="dim">This run has no archive snapshots.</p>;
  const filled = snap.cells.filter((c) => c.elite_id).length;
  const cell = (m: string, t: TaskType, ch: ChainName) => snap.cells.find((c) => c.model === m && c.task_type === t && c.chain === ch);
  const prev = idx > 0 ? snapshots[idx - 1] : null;
  const changed = (m: string, t: TaskType, ch: ChainName) => {
    if (!prev) return false;
    const a = prev.cells.find((c) => c.model === m && c.task_type === t && c.chain === ch);
    return (a?.elite_id ?? null) !== (cell(m, t, ch)?.elite_id ?? null);
  };

  return (
    <div className="archive">
      <div className="archive-controls">
        <label className="scrub">
          <span>Epoch {snap.epoch}</span>
          <input
            type="range"
            min={0}
            max={last}
            value={idx}
            onChange={(e) => setIdx(Number(e.target.value))}
            aria-valuetext={`Epoch ${snap.epoch}`}
          />
        </label>
        <p aria-live="polite">
          {filled} of {snap.cells.length} niches hold an elite. Outlined cells changed hands this epoch.
        </p>
      </div>
      <div className="archive-panels">
        {models.map((m) => (
          <section key={m} className="archive-panel" aria-label={`${modelLabel(m)} strategist niches`}>
            <h3>{modelLabel(m)}</h3>
            <table className="grid-table">
              <thead>
                <tr>
                  <td />
                  {chains.map((c) => (
                    <th key={c} scope="col">{CHAIN_LABEL[c]}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {tasks.map((t) => (
                  <tr key={t}>
                    <th scope="row">{TASK_LABEL[t]}</th>
                    {chains.map((ch) => {
                      const c = cell(m, t, ch);
                      const e = c?.elite_id ? names[c.elite_id] : null;
                      const dead = e && e.dead_by !== null && e.dead_by <= snap.epoch;
                      return (
                        <td key={ch} className={`cell${c?.elite_id ? "" : " cell-empty"}${changed(m, t, ch) ? " cell-new" : ""}`}
                          style={c?.fitness_usd != null ? { background: pnlColor(c.fitness_usd, scale) } : undefined}>
                          {c?.elite_id ? (
                            <a href={`${base}/agents/${c.elite_id}/`}>
                              <span className="cell-name">{dead ? "† " : ""}{e?.name ?? c.elite_id}</span>
                              <span className="cell-fit">{fmtUsd(c.fitness_usd ?? 0, { sign: true })}</span>
                            </a>
                          ) : (
                            <span className="cell-none">empty</span>
                          )}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ))}
      </div>
    </div>
  );
}
