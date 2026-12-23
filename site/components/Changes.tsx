import { changeInWords } from "@/lib/plain";
import type { AgentRecord } from "@/lib/run-bundle";

/** What a child changed, one setting per line. */
export default function Changes({ diff }: { diff: AgentRecord["genome_diff"] }) {
  const trade = diff.find((d) => d.path === "task_type");
  if (trade) return <p>It took up its other parent&apos;s way of trading, with that parent&apos;s settings.</p>;
  return (
    <dl className="traits traits-wide">
      {diff.map((d, i) => {
        const c = changeInWords(d);
        return c ? (
          <div key={i}>
            <dt>{c.what}</dt>
            <dd>
              {c.from && (
                <>
                  <span className="dim">{c.from}</span> <span aria-label="became">→</span>{" "}
                </>
              )}
              {c.to}
            </dd>
          </div>
        ) : null;
      })}
    </dl>
  );
}
