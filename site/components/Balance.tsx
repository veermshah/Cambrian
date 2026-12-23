// The brass balance from the film. Each weight is one complete run; it sits
// in the pan of whichever side did better on ten days neither had seen.

export interface HoldoutRun { seed: number; evolved: number; founders: number }

export function Balance({ runs }: { runs: HoldoutRun[] }) {
  const evolved = runs.filter((r) => r.evolved > r.founders), founders = runs.filter((r) => r.evolved <= r.founders);
  const W = 760, H = 400, cx = W / 2, beam = 78, reach = 210;
  const tilt = Math.max(-1, Math.min(1, (evolved.length - founders.length) / Math.max(1, runs.length))) * 34;
  const pan = (side: -1 | 1, list: HoldoutRun[], label: string) => {
    const x = cx + side * reach, y = beam - side * tilt, floor = y + 178;
    const w = 42, gap = 5, perRow = 4;
    return (
      <g>
        <path d={`M ${x} ${y} L ${x - 104} ${floor} M ${x} ${y} L ${x + 104} ${floor} M ${x} ${y} V ${floor}`} className="string" />
        {list.map((r, i) => {
          const row = Math.floor(i / perRow), inRow = Math.min(perRow, list.length - row * perRow);
          const px = x - (inRow * w + (inRow - 1) * gap) / 2 + (i % perRow) * (w + gap), py = floor - 62 - row * 64;
          return (
            <g key={r.seed}>
              <title>{`Run ${r.seed}: evolved $${r.evolved.toFixed(2)}, founders $${r.founders.toFixed(2)} per agent`}</title>
              <path d={`M ${px + 14} ${py + 16} Q ${px + 21} ${py + 9} ${px + 15} ${py + 4} Q ${px + 21} ${py - 5} ${px + 27} ${py + 4} Q ${px + 21} ${py + 9} ${px + 28} ${py + 16} Z`} className="brass" />
              <rect x={px} y={py + 15} width={w} height={46} rx={3} className="brass" />
              <rect x={px} y={py + 15} width={w} height={46} rx={3} fill="url(#brass-shade)" />
              <circle cx={px + w / 2} cy={py + 38} r={13} className="weight-face" />
              <text x={px + w / 2} y={py + 44} textAnchor="middle" className="weight-n">{r.seed}</text>
            </g>
          );
        })}
        <path d={`M ${x - 112} ${floor} H ${x + 112} Q ${x + 104} ${floor + 14} ${x} ${floor + 14} Q ${x - 104} ${floor + 14} ${x - 112} ${floor} Z`} className="brass" />
        <path d={`M ${x - 112} ${floor} H ${x + 112} Q ${x + 104} ${floor + 14} ${x} ${floor + 14} Q ${x - 104} ${floor + 14} ${x - 112} ${floor} Z`} fill="url(#brass-shade)" />
        <text x={x} y={floor + 52} textAnchor="middle" className="pan-label">{label}</text>
      </g>
    );
  };
  return (
    <svg className="balance" viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`A balance. Evolution did better in ${evolved.length} of ${runs.length} runs (runs ${evolved.map((r) => r.seed).join(", ")}); the founders did better in ${founders.length} (runs ${founders.map((r) => r.seed).join(", ")}).`}>
      <defs>
        <pattern id="brass-shade" width="3.4" height="60" patternUnits="userSpaceOnUse">
          <rect x="1" width="0.8" height="60" fill="var(--ink)" opacity="0.4" />
        </pattern>
      </defs>
      <path d={`M ${cx} 20 L ${cx + 3} 62 H ${cx - 3} Z`} fill="var(--ink)" />
      <path d={`M ${cx - 11} 92 Q ${cx - 6} 130 ${cx - 12} 170 Q ${cx - 6} 260 ${cx - 13} 352 H ${cx + 13} Q ${cx + 6} 260 ${cx + 12} 170 Q ${cx + 6} 130 ${cx + 11} 92 Z`} className="brass" />
      <path d={`M ${cx - 11} 92 Q ${cx - 6} 130 ${cx - 12} 170 Q ${cx - 6} 260 ${cx - 13} 352 H ${cx + 13} Q ${cx + 6} 260 ${cx + 12} 170 Q ${cx + 6} 130 ${cx + 11} 92 Z`} fill="url(#brass-shade)" />
      <path d={`M ${cx - 70} 356 Q ${cx} 340 ${cx + 70} 356 V 368 H ${cx - 70} Z`} className="brass" />
      <path d={`M ${cx - 70} 356 Q ${cx} 340 ${cx + 70} 356 V 368 H ${cx - 70} Z`} fill="url(#brass-shade)" />
      <path d={`M ${cx - reach} ${beam + tilt - 3} L ${cx} ${beam - 9} L ${cx + reach} ${beam - tilt - 3} V ${beam - tilt + 3} L ${cx} ${beam + 9} L ${cx - reach} ${beam + tilt + 3} Z`} className="brass" />
      <circle cx={cx} cy={beam} r={9} className="brass" />
      <circle cx={cx} cy={beam} r={2.5} fill="var(--ink)" />
      {pan(-1, evolved, "Evolved")}
      {pan(1, founders, "Founders")}
    </svg>
  );
}
