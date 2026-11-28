import { ImageResponse } from "next/og";
import { getDefaultRun } from "@/lib/data";
import { treeData } from "@/lib/phylo";
import { pnlColor, pnlScale } from "@/lib/derive";

// Share card, rendered once at build time from the default run.
export const dynamic = "force-static";

const size = { width: 1200, height: 630 };

export function GET() {
  const bundle = getDefaultRun();
  const t = treeData(bundle);
  const scale = pnlScale(bundle.agents);
  const W = 1200, H = 630, left = 60, right = 1140, top = 250, bottom = 600;
  const N = t.epochCount;
  const x = (e: number) => left + (e / N) * (right - left);
  const rowH = (bottom - top) / Math.max(1, t.agents.length);
  const y = (id: string) => top + t.rows[id] * rowH + rowH / 2;
  const lines: React.ReactNode[] = [];
  for (const a of t.agents) {
    const s = a.origin === "seed" ? x(a.born - 1) : x(a.born);
    const e = x(a.died ?? N);
    if (a.parent && t.rows[a.parent] !== undefined) {
      lines.push(<line key={`l${a.id}`} x1={s} x2={s} y1={y(a.parent)} y2={y(a.id)} stroke="#3d5262" strokeWidth={1.5} />);
    }
    lines.push(
      <line key={a.id} x1={s} x2={e} y1={y(a.id)} y2={y(a.id)} stroke={pnlColor(a.net, scale)} strokeWidth={Math.max(2, rowH * 0.5)} opacity={a.died ? 0.5 : 1} />,
    );
  }
  return new ImageResponse(
    (
      <div style={{ width: W, height: H, display: "flex", flexDirection: "column", background: "#152029", color: "#ece4d2", padding: "48px 60px", position: "relative" }}>
        <div style={{ fontSize: 30, color: "#52c7b8", display: "flex" }}>Cambrian</div>
        <div style={{ fontSize: 64, lineHeight: 1.05, marginTop: 12, display: "flex" }}>Evolve the harness, not the model.</div>
        <div style={{ fontSize: 26, color: "#a3b2ba", marginTop: 14, display: "flex" }}>
          {`${t.agents.length} trading agents, ${bundle.agents.filter((a) => a.status === "dead").length} deaths, one sealed held-out test.`}
        </div>
        <svg width={W} height={H} viewBox={`0 0 ${W} ${H}`} style={{ position: "absolute", left: 0, top: 0 }}>
          {lines}
        </svg>
      </div>
    ),
    size,
  );
}
