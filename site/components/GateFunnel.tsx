import Link from "next/link";
import type { RunBundle, OffspringProposal } from "@/lib/run-bundle";
import { llmGatesRan } from "@/lib/derive";

export const GATES: { key: NonNullable<OffspringProposal["rejected_at"]>; label: string; what: string; llm: boolean }[] = [
  { key: "novelty", label: "Novelty", what: "Not a near copy of a living agent", llm: false },
  { key: "quality", label: "Quality check", what: "An LLM reads the genome for coherence", llm: true },
  { key: "adversarial", label: "Bull and bear review", what: "Two LLM advocates argue, a third decides", llm: true },
  { key: "backtest", label: "Backtest", what: "Must not lose money on recent market data", llm: false },
  { key: "significance", label: "Significance", what: "Not clearly worse than its parent (z above -1)", llm: false },
];

export function GateFunnel({ bundle, base }: { bundle: RunBundle; base: string }) {
  const total = bundle.proposals.length;
  if (!total) return null;
  const llm = llmGatesRan(bundle);
  let remaining = total;
  const rows = GATES.map((g) => {
    const out = bundle.proposals.filter((p) => p.rejected_at === g.key).length;
    const row = { ...g, in: remaining, out };
    remaining -= out;
    return row;
  });
  return (
    <figure className="funnel">
      <figcaption>
        <strong>{total} offspring proposed</strong> over the run. {remaining} were born.{" "}
        <Link href={`${base}/timeline/#events`}>See each rejection</Link>
      </figcaption>
      <ol>
        {rows.map((r) => (
          <li key={r.key} className={r.llm && !llm ? "funnel-off" : undefined}>
            <div className="funnel-name">
              {r.label}
              <span className="dim">{r.llm && !llm ? "Not run in this run: no LLM was available" : r.what}</span>
            </div>
            <div className="funnel-bar" aria-hidden="true">
              <span className="funnel-pass" style={{ width: `${((r.in - r.out) / total) * 100}%` }} />
              <span className="funnel-fail" style={{ width: `${(r.out / total) * 100}%` }} />
            </div>
            <div className="funnel-count">
              <span className="neg">{r.out}</span> <span className="dim">rejected of {r.in}</span>
            </div>
          </li>
        ))}
      </ol>
    </figure>
  );
}
