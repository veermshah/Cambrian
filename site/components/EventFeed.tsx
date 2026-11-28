"use client";

import { useMemo, useState } from "react";
import type { RunEvent } from "@/lib/run-bundle";

const TYPES: { key: RunEvent["type"]; label: string }[] = [
  { key: "birth", label: "Births" },
  { key: "death", label: "Deaths" },
  { key: "proposal_rejected", label: "Rejections" },
  { key: "strategist", label: "Strategist changes" },
  { key: "pause", label: "Pauses" },
  { key: "resume", label: "Resumes" },
  { key: "milestone", label: "Milestones" },
];

const GLYPH: Record<RunEvent["type"], string> = {
  birth: "+",
  death: "†",
  pause: "‖",
  resume: "▸",
  proposal_rejected: "×",
  strategist: "~",
  milestone: "◆",
};

export default function EventFeed({ events, base, regimes }: { events: RunEvent[]; base: string; regimes: Record<number, string> }) {
  const present = new Set(events.map((e) => e.type));
  const [on, setOn] = useState<Set<RunEvent["type"]>>(
    () => new Set(["birth", "death", "proposal_rejected", "milestone"].filter((t) => present.has(t as RunEvent["type"])) as RunEvent["type"][]),
  );
  const shown = useMemo(() => events.filter((e) => on.has(e.type)), [events, on]);
  const byEpoch = useMemo(() => {
    const m = new Map<number, RunEvent[]>();
    for (const e of shown) m.set(e.epoch, [...(m.get(e.epoch) ?? []), e]);
    return [...m.entries()].sort((a, b) => a[0] - b[0]);
  }, [shown]);
  const toggle = (t: RunEvent["type"]) =>
    setOn((s) => {
      const n = new Set(s);
      if (n.has(t)) n.delete(t);
      else n.add(t);
      return n;
    });

  return (
    <div className="feed">
      <fieldset className="chips">
        <legend className="visually-hidden">Show event types</legend>
        {TYPES.filter((t) => present.has(t.key)).map((t) => (
          <label key={t.key} className={`chip ev-${t.key}`}>
            <input type="checkbox" checked={on.has(t.key)} onChange={() => toggle(t.key)} />
            <span aria-hidden="true" className="chip-glyph">{GLYPH[t.key]}</span>
            {t.label}
            <span className="dim"> {events.filter((e) => e.type === t.key).length}</span>
          </label>
        ))}
      </fieldset>
      {byEpoch.length === 0 && <p className="dim">No events match. Turn on a type above.</p>}
      <ol className="feed-epochs">
        {byEpoch.map(([epoch, list]) => (
          <li key={epoch}>
            <h3 className="feed-epoch">
              Epoch {epoch}
              {regimes[epoch] && <span className={`regime-chip regime-${regimes[epoch]}`}>{regimes[epoch]}</span>}
            </h3>
            <ul>
              {list.map((e, i) => (
                <li key={i} className={`ev ev-${e.type}`}>
                  <span className="ev-glyph" aria-hidden="true">{GLYPH[e.type]}</span>
                  <span className="visually-hidden">{e.type.replace(/_/g, " ")}: </span>
                  {e.agent_id ? <a href={`${base}/agents/${e.agent_id}/`}>{e.text}</a> : <span>{e.text}</span>}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ol>
    </div>
  );
}
