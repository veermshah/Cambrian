import type { ReactNode } from "react";

/** A double-ruled engraver's plate with an optional figure caption below the drawing. */
export function Plate({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={`plate${className ? ` ${className}` : ""}`}>{children}</div>;
}

/** "Fig. 3. How a day goes." The number is spoken with the caption. */
export function Fig({ n, children }: { n: number | string; children: ReactNode }) {
  return (
    <span className="fig">
      <span className="fig-n">Fig. {n}.</span> {children}
    </span>
  );
}

/** The engraved title from the film: coral capitals cut with horizontal lines, and a ruled shadow. */
export function EngravedTitle({ text }: { text: string }) {
  const w = 1000, h = 190;
  const common = { x: w / 2, y: 152, textAnchor: "middle" as const, textLength: 940, lengthAdjust: "spacingAndGlyphs" as const };
  return (
    <svg className="engraved" viewBox={`0 0 ${w} ${h}`} role="img" aria-label={text}>
      <defs>
        <pattern id="cut" width="8" height="5.2" patternUnits="userSpaceOnUse">
          <rect width="8" height="5.2" fill="var(--coral)" />
          <rect y="1.6" width="8" height="1.5" fill="var(--ink)" opacity="0.72" />
        </pattern>
        <pattern id="shade" width="8" height="4" patternUnits="userSpaceOnUse">
          <rect y="1" width="8" height="1.5" fill="var(--ink)" />
        </pattern>
        <linearGradient id="lit" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0.3" stopColor="var(--coral)" stopOpacity="0.75" />
          <stop offset="0.75" stopColor="var(--coral)" stopOpacity="0" />
        </linearGradient>
      </defs>
      <g aria-hidden="true">
        <text {...common} x={w / 2 + 9} y={161} fill="url(#shade)">{text}</text>
        <text {...common} fill="var(--paper)" stroke="var(--paper)" strokeWidth="9">{text}</text>
        <text {...common} fill="url(#cut)" stroke="var(--ink)" strokeWidth="3">{text}</text>
        <text {...common} fill="url(#lit)">{text}</text>
      </g>
    </svg>
  );
}

/** A strip of engraved water, used between sections. */
export function Tide() {
  const w = 1440;
  const wave = (y: number, a: number, k: number, p: number) => {
    let d = "";
    for (let x = 0; x <= w; x += 24) d += `${x ? "L" : "M"}${x} ${(y + a * Math.sin(x / k + p) + a * 0.5 * Math.sin(x / (k * 0.43) + p * 2)).toFixed(1)}`;
    return d;
  };
  return (
    <svg className="tide-strip" viewBox={`0 0 ${w} 64`} preserveAspectRatio="none" aria-hidden="true">
      <path d={`${wave(12, 5, 61, 0)} L ${w} 64 L 0 64 Z`} className="tide" />
      {[12, 22, 31, 41, 51].map((y, i) => (
        <path key={y} d={wave(y, 5 - i * 0.6, 61 + i * 9, i * 0.8)} fill="none" stroke="var(--ink)" strokeWidth={i ? 0.8 : 1.6} opacity={i ? 0.55 : 1} strokeDasharray={i ? `${120 - i * 14} ${10 + i * 8}` : undefined} vectorEffect="non-scaling-stroke" />
      ))}
    </svg>
  );
}
