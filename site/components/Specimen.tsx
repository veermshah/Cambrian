"use client";

// One agent, engraved. The body is computed from the agent's genome
// (lib/genes.ts) and drawn on a transparent canvas, so the page's paper
// shows through. Drawing waits until the plate is near the viewport and runs
// one plate at a time, so a page of thirty animals never blocks scrolling.

import { useEffect, useRef } from "react";
import { INK, Stage, View } from "@/lib/engraver/engine";
import * as rigs from "@/lib/engraver/rigs";
import type { Anatomy, Genes, Pose } from "@/lib/engraver/rigs";
import type { Kind } from "@/lib/genes";

export type Creature = Kind | "bull" | "bear";

// How each animal lies on the page, and which way it faces before any flip.
const POSE: Record<Creature, { roll: number; turn?: number; flip?: number }> = {
  waptia: { roll: 74 },
  aysheaia: { roll: 74 },
  anomalocaris: { roll: 26, turn: -6 },
  opabinia: { roll: 62 },
  hallucigenia: { roll: 72 },
  wiwaxia: { roll: 62 },
  marrella: { roll: 22, turn: -5 },
  pikaia: { roll: 90 },
  bull: { roll: 30 },
  bear: { roll: 76 },
};

let wash: Promise<HTMLImageElement | null> | null = null;
function loadWash(): Promise<HTMLImageElement | null> {
  wash ??= new Promise((resolve) => {
    const im = new Image();
    im.onload = () => resolve(im);
    im.onerror = () => resolve(null); // flat colour is fine
    im.src = "/plate/wash.webp";
  });
  return wash;
}

const queue: (() => void)[] = [];
let pumping = false;
function enqueue(job: () => void) {
  queue.push(job);
  if (pumping) return;
  pumping = true;
  const pump = () => {
    queue.shift()?.();
    if (queue.length) requestAnimationFrame(pump);
    else pumping = false;
  };
  requestAnimationFrame(pump);
}

interface Props {
  kind: Creature;
  genes?: Genes;
  /** Text for screen readers. Leave out when the animal is only decoration. */
  label?: string;
  faces?: "left" | "right";
  /** A dead agent is printed without colour and struck out. */
  dead?: boolean;
  /** Printed without colour, but not struck out. */
  plain?: boolean;
  /** Moves its limbs while on screen, unless the reader prefers less motion. */
  alive?: boolean;
  /** Extra pose values, such as { trunk: 1 }. */
  pose?: Pose;
  className?: string;
  /** Called after drawing with the animal's anatomy, in fractions of the canvas. */
  onDrawn?: (at: Anatomy, w: number, h: number) => void;
}

export default function Specimen({ kind, genes, label, faces = "left", dead, plain, alive, pose, className, onDrawn }: Props) {
  const ref = useRef<HTMLCanvasElement>(null);
  const drawn = useRef(onDrawn);
  drawn.current = onDrawn;
  const key = JSON.stringify([kind, genes, faces, dead, plain, alive, pose]);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    let gone = false;
    let timer: ReturnType<typeof setInterval> | undefined;
    let seen = false;
    let size = "";

    const draw = async (animate: boolean) => {
      const box = canvas.getBoundingClientRect();
      if (!box.width || !box.height) return;
      const dpr = Math.min(2, window.devicePixelRatio || 1);
      const w = Math.round(box.width * dpr), h = Math.round(box.height * dpr);
      if (size === `${w}x${h}` && !animate) return;
      size = `${w}x${h}`;
      const tex = await loadWash();
      if (gone) return;
      enqueue(() => {
        if (gone) return;
        clearInterval(timer);
        const ctx = canvas.getContext("2d");
        if (!ctx) return;
        canvas.width = w;
        canvas.height = h;
        const st = new Stage(w, h, tex);
        const rig = rigs[kind](genes ?? {});
        const p = POSE[kind];
        const flip = faces === "right" ? 1 : -1;
        const base = { roll: p.roll, turn: p.turn ?? 0, flip };
        const still: Pose = { t: 0.35, ...pose };
        // Fit the animal to the plate: measure it once at a trial size.
        const b = st.measure(() => rig(st, new View({ ...base, x: 0, y: 0, s: 1000 }), still));
        const bw = b[2] - b[0], bh = b[3] - b[1];
        const k = Math.min((w * 0.88) / bw, (h * 0.84) / bh);
        const at = { ...base, x: w / 2 - ((b[0] + b[2]) / 2) * k, y: h / 2 - ((b[1] + b[3]) / 2) * k, s: 1000 * k };
        const long = Math.max(bw, bh) * k;
        // Line weight follows the printed size, as on the film's plates.
        st.spacing = Math.max(2.5, Math.min(5.2, 2.1 + long / 420));
        st.lw = Math.max(0.55, Math.min(1, st.spacing / 5));
        st.noTint = Boolean(dead || plain);
        const print = (q: Pose, boil: number) => {
          st.boil = boil;
          st.begin();
          const v = new View(at);
          st.shadow(() => rig(st, v, q), long * 0.022, long * 0.03, { alpha: dead ? 0.3 : 0.5, soft: 2, period: Math.max(3, st.spacing * 0.95) });
          const spots = rig(st, v, q);
          if (dead) {
            const n = 7;
            st.ink.fillStyle = INK;
            for (let i = 0; i < n; i++) {
              const x = w * 0.2 + (i / (n - 1)) * w * 0.5, sway = Math.sin(i * 2.3) * h * 0.05;
              st.stroke([[x - w * 0.07, h * 0.8 + sway], [x + w * 0.05, h * 0.5], [x + w * 0.17, h * 0.2 + sway]], (u) => st.lw * 2.1 * (0.5 + Math.sin(u * Math.PI)), i + 3, 2);
            }
          }
          st.end(ctx);
          return spots;
        };
        const spots = print(still, 0);
        canvas.dataset.ready = "";
        drawn.current?.(spots, w, h);
        if (alive && !dead && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
          let n = 0;
          timer = setInterval(() => {
            if (!seen || document.hidden) return;
            n++;
            print({ ...still, t: 0.35 + n / 14 }, Math.floor(n / 2) % 3);
          }, 1000 / 10);
        }
      });
    };

    const io = new IntersectionObserver(
      ([e]) => {
        seen = e.isIntersecting;
        if (seen) void draw(false);
      },
      { rootMargin: "300px" },
    );
    io.observe(canvas);
    const ro = new ResizeObserver(() => (seen || size) && void draw(false));
    ro.observe(canvas);
    return () => {
      gone = true;
      clearInterval(timer);
      io.disconnect();
      ro.disconnect();
    };
    // key covers every prop that changes the drawing.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  return (
    <canvas
      ref={ref}
      className={`specimen${className ? ` ${className}` : ""}`}
      {...(label ? { role: "img", "aria-label": label } : { "aria-hidden": true })}
    />
  );
}
