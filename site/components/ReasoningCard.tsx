import Link from "next/link";
import type { StrategistDecision, RunBundle } from "@/lib/run-bundle";
import { fmtInt, modelLabel } from "@/lib/derive";

export function BrainTag({ brain, model }: { brain: RunBundle["run"]["brain"]; model: string }) {
  return brain === "claude" ? (
    <span className="brain-tag brain-claude">{modelLabel(model)} via the Anthropic API</span>
  ) : (
    <span className="brain-tag brain-offline" title="Produced by Cambrian's deterministic offline brain, not by Claude">
      Offline stand-in for {modelLabel(model)}
    </span>
  );
}

export function ConfigChanges({ changes }: { changes: Record<string, unknown> }) {
  const entries = Object.entries(changes);
  if (!entries.length) return <span className="dim">No config change</span>;
  return (
    <ul className="changes">
      {entries.map(([k, v]) => (
        <li key={k}>
          <code>{k}</code> set to <code>{typeof v === "object" ? JSON.stringify(v) : String(v)}</code>
        </li>
      ))}
    </ul>
  );
}

export function ReasoningCard({
  decision,
  agentName,
  href,
  brain,
  context,
}: {
  decision: StrategistDecision;
  agentName: string;
  href: string;
  brain: RunBundle["run"]["brain"];
  context?: string;
}) {
  return (
    <article className="reasoning">
      <p className="reasoning-head">
        <Link href={href}>{agentName}</Link>
        <span className="dim">, epoch {decision.epoch}{context ? `. ${context}` : ""}</span>
      </p>
      <blockquote className="reasoning-text">{decision.reasoning}</blockquote>
      <div className="reasoning-foot">
        <span className="signal">{decision.action_signal.replace(/_/g, " ")}</span>
        <ConfigChanges changes={decision.config_changes} />
        <span className="dim">
          {fmtInt(decision.input_tokens)} in, {fmtInt(decision.output_tokens)} out, ${decision.cost_usd.toFixed(3)}
        </span>
        <BrainTag brain={brain} model={decision.model} />
      </div>
    </article>
  );
}
