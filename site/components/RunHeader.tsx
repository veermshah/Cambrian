import type { RunBundle } from "@/lib/run-bundle";
import { brainLabel, fmtDate, isSampleRun, modeLabel } from "@/lib/derive";
import SectionNav from "./SectionNav";

export function RunBadges({ bundle }: { bundle: RunBundle }) {
  const r = bundle.run;
  return (
    <ul className="badges" aria-label="How this run was produced">
      <li className={`badge ${r.mode === "devnet" ? "badge-live" : "badge-sim"}`} title={`Mode: ${r.mode}`}>
        {modeLabel(r.mode)}
      </li>
      <li className={`badge ${r.brain === "claude" ? "badge-claude" : "badge-offline"}`} title={r.brain === "claude" ? "Strategist and orchestrator calls went to the Anthropic API" : "A deterministic stand-in produced every strategist and orchestrator output; no Claude calls were made"}>
        {brainLabel(r.brain)}
      </li>
      <li className="badge badge-plain" title={`Market: ${r.market_source}`}>
        Market: {r.market_source}
      </li>
    </ul>
  );
}

export function SampleNotice({ bundle }: { bundle: RunBundle }) {
  if (!isSampleRun(bundle) && bundle.run.brain === "claude") return null;
  const sample = isSampleRun(bundle);
  return (
    <aside className="notice" role="note">
      <details>
        <summary>
          <strong>{sample ? "Generated sample data, not a real run." : "Offline brain: this run made no Claude calls."}</strong>{" "}
          <span className="dim">
            {sample
              ? "Numbers, agents and reasoning come from a layout script."
              : "Strategist text is a deterministic stand-in. The market is simulated."}
          </span>
        </summary>
        {bundle.run.notes.length > 0 && (
          <ul>
            {bundle.run.notes.map((n) => (
              <li key={n}>{n}</li>
            ))}
          </ul>
        )}
      </details>
    </aside>
  );
}

export default function RunHeader({ bundle, base }: { bundle: RunBundle; base: string }) {
  const r = bundle.run;
  return (
    <div className="run-header">
      <div className="wrap">
        <div className="run-line">
          <p className="run-title">
            <span className="dim">Run</span> {r.title} <span className="dim">recorded {fmtDate(r.created_at)}</span>
          </p>
          <RunBadges bundle={bundle} />
        </div>
        <SectionNav base={base} run={r.id} />
      </div>
    </div>
  );
}
