"use client";

// Fig. 1: one agent at full size, with leader lines from its body to the
// settings that shaped it. On narrow screens the labels move below the
// drawing and carry numbers instead.

import { useState } from "react";
import Specimen from "./Specimen";
import type { Body } from "@/lib/genes";
import type { Anatomy, Point } from "@/lib/engraver/rigs";

export interface Label {
  spot: "eye" | "limb" | "tail";
  title: string;
  text: string;
}
const PLACE: Record<Label["spot"], { x: number; y: number }> = {
  eye: { x: 0.02, y: 0.76 },
  limb: { x: 0.72, y: 0.8 },
  tail: { x: 0.7, y: 0.07 },
};

export default function AnatomyPlate({ body, labels, name }: { body: Body; labels: Label[]; name: string }) {
  const [spots, setSpots] = useState<Partial<Record<Label["spot"], [number, number]>>>({});
  const drawn = (a: Anatomy, w: number, h: number) => {
    const f = (p?: Point): [number, number] | undefined => (p ? [p[0] / w, p[1] / h] : undefined);
    setSpots({ eye: f(a.eye), limb: f(a.limb?.(4, 0.6)), tail: f(a.fluke) });
  };
  return (
    <div className="anatomy">
      <div className="anatomy-stage">
        <Specimen {...body} alive={false} onDrawn={drawn} className="anatomy-animal" label={`${name}, engraved from its settings`} />
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          {labels.map((l) => {
            const p = spots[l.spot];
            if (!p) return null;
            const at = PLACE[l.spot];
            return (
              <line key={l.spot} className="leader" x1={(at.x + 0.08) * 100} y1={(l.spot === "tail" ? at.y + 0.13 : at.y - 0.01) * 100} x2={p[0] * 100} y2={p[1] * 100} vectorEffect="non-scaling-stroke" />
            );
          })}
        </svg>
        {labels.map((l, i) => {
          const p = spots[l.spot];
          return p ? (
            <span key={l.spot} className="leader-end" style={{ left: `${p[0] * 100}%`, top: `${p[1] * 100}%` }} aria-hidden="true">
              <span>{i + 1}</span>
            </span>
          ) : null;
        })}
      </div>
      <ol className="anatomy-labels">
        {labels.map((l) => (
          <li key={l.spot} style={{ "--x": `${PLACE[l.spot].x * 100}%`, "--y": `${PLACE[l.spot].y * 100}%` } as React.CSSProperties}>
            <strong>{l.title}</strong> <span>{l.text}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}
