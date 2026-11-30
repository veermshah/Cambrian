import Link from "next/link";
import type { AgentRecord, OffspringProposal, RunBundle } from "@/lib/run-bundle";
import { CHAIN_LABEL, TASK_LABEL, fmtGene, fmtPct, fmtUsd, llmGatesRan, modelLabel, pnlColor, pnlScale } from "@/lib/derive";
import { EquityChart } from "@/components/charts";
import { GATES } from "@/components/GateFunnel";
import RunHeader from "@/components/RunHeader";
import { BrainTag, ConfigChanges } from "@/components/ReasoningCard";

const show = fmtGene;
const DECISIONS_SHOWN = 40;

function AgentLink({ id, byId, base }: { id: string | null; byId: Map<string, AgentRecord>; base: string }) {
  if (!id) return null;
  const a = byId.get(id);
  return (
    <Link href={`${base}/agents/${id}/`} className={a?.status === "dead" ? "is-dead-link" : undefined}>
      {a?.status === "dead" ? "† " : ""}
      {a?.name ?? id}
    </Link>
  );
}

function GateTrail({ p, llm }: { p: OffspringProposal; llm: boolean }) {
  const failIdx = p.rejected_at ? GATES.findIndex((g) => g.key === p.rejected_at) : -1;
  return (
    <ol className="trail" aria-label={p.verdict === "approved" ? "Passed every gate" : `Rejected at the ${p.rejected_at} gate`}>
      {GATES.map((g, i) => {
        let state = failIdx === -1 ? "pass" : i < failIdx ? "pass" : i === failIdx ? "fail" : "skip";
        if (g.llm && !llm && state === "pass") state = "off";
        return (
          <li key={g.key} className={`trail-${state}`}>
            <span className="trail-dot" aria-hidden="true">{state === "pass" ? "✓" : state === "fail" ? "×" : ""}</span>
            {g.label}
            {state === "off" && <span className="visually-hidden"> (not run)</span>}
          </li>
        );
      })}
    </ol>
  );
}

function ProposalCard({ p, byId, base, brain, llm }: { p: OffspringProposal; byId: Map<string, AgentRecord>; base: string; brain: RunBundle["run"]["brain"]; llm: boolean }) {
  return (
    <article className={`proposal proposal-${p.verdict}`}>
      <header className="proposal-head">
        <p>
          <strong>Epoch {p.epoch}</strong>, {p.method}
          {p.second_parent_id && (
            <>
              {" "}with <AgentLink id={p.second_parent_id} byId={byId} base={base} />
            </>
          )}
          {": "}
          {p.verdict === "approved" ? (
            <>
              born as <AgentLink id={p.child_id} byId={byId} base={base} />
            </>
          ) : (
            <span className="neg">rejected at {p.rejected_at}</span>
          )}
        </p>
        <GateTrail p={p} llm={llm} />
      </header>
      <p>{p.rationale}</p>
      {p.quality_note && (
        <p>
          <span className="dim">Quality check:</span> {p.quality_note}
        </p>
      )}
      {(p.bull_case || p.bear_case) && (
        <div className="debate">
          {p.bull_case && (
            <p className="bull">
              <span className="dim">Bull case:</span> {p.bull_case}
            </p>
          )}
          {p.bear_case && (
            <p className="bear">
              <span className="dim">Bear case:</span> {p.bear_case}
            </p>
          )}
          {p.synthesis && (
            <p className="synth">
              <span className="dim">Judge:</span> {p.synthesis}
            </p>
          )}
        </div>
      )}
      {p.backtest && (
        <p className="backtest">
          Backtest: child {fmtUsd(p.backtest.pnl_usd, { sign: true })} against parent{" "}
          {fmtUsd(p.backtest.parent_pnl_usd, { sign: true })} over {p.backtest.trades} trades, z = {p.backtest.z_score.toFixed(2)}
        </p>
      )}
      {brain !== "claude" && <p className="fine dim">Review text from the offline stand-in, not Claude.</p>}
    </article>
  );
}

export default function AgentView({ bundle, base, agent }: { bundle: RunBundle; base: string; agent: AgentRecord }) {
  const byId = new Map(bundle.agents.map((a) => [a.id, a]));
  const a = agent;
  const scale = pnlScale(bundle.agents);
  const decisions = bundle.decisions.filter((d) => d.agent_id === a.id).sort((p, q) => (p.at < q.at ? 1 : -1));
  const asParent = bundle.proposals.filter((p) => p.parent_id === a.id || p.second_parent_id === a.id).sort((p, q) => q.epoch - p.epoch);
  const origin = bundle.proposals.find((p) => p.child_id === a.id);
  const lesson = bundle.lessons.find((l) => l.agent_id === a.id);
  const g = a.genome;
  const llmShare = a.gross_pnl_usd > 0 ? a.llm_cost_usd / a.gross_pnl_usd : null;
  const llm = llmGatesRan(bundle);

  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <article className="wrap section agent">
        <header className="agent-head">
          <p className="crumb">
            <Link href={`${base}/tree/`}>Family tree</Link> <span aria-hidden="true">/</span> {a.id}
          </p>
          <h1 className={a.status === "dead" ? "is-dead" : undefined}>
            {a.status === "dead" && <span className="dagger" aria-hidden="true">† </span>}
            {a.name}
          </h1>
          <p className="agent-sub">
            {TASK_LABEL[a.task_type]} on {CHAIN_LABEL[a.chain]}, with a {modelLabel(a.model)} strategist. Generation{" "}
            {a.generation}.{" "}
            {a.origin === "seed" ? (
              <>Seeded by hand at the start of the run.</>
            ) : (
              <>
                Born in epoch {a.birth_epoch} by {a.origin} from <AgentLink id={a.parent_id} byId={byId} base={base} />
                {a.second_parent_id && (
                  <>
                    {" "}and <AgentLink id={a.second_parent_id} byId={byId} base={base} />
                  </>
                )}
                .
              </>
            )}{" "}
            {a.status === "dead" ? (
              <span className="neg">Died in epoch {a.death_epoch}.</span>
            ) : a.status === "paused" ? (
              <span>Paused at the end of the run.</span>
            ) : (
              <span className="pos">Alive at the end of the run.</span>
            )}
          </p>
        </header>

        {a.status === "dead" && (
          <section className="obit wide" aria-labelledby="obit-title">
            <h2 id="obit-title">Postmortem</h2>
            {a.cause_of_death && <p className="cause">{a.cause_of_death}</p>}
            {a.obituary && <p className="obit-text">{a.obituary}</p>}
            {lesson && (
              <p className="lesson">
                <span className="dim">Lesson shared with the living ({lesson.category}):</span> {lesson.text}
              </p>
            )}
          </section>
        )}

        <dl className="ledger compact">
          <div>
            <dt>net P&amp;L</dt>
            <dd style={{ color: pnlColor(a.net_pnl_usd, scale) }}>{fmtUsd(a.net_pnl_usd, { sign: true })}</dd>
          </div>
          <div>
            <dt>gross trading P&amp;L</dt>
            <dd>{fmtUsd(a.gross_pnl_usd, { sign: true })}</dd>
          </div>
          <div>
            <dt>paid for its own LLM calls</dt>
            <dd>
              {fmtUsd(a.llm_cost_usd)}
              {llmShare !== null && <span className="of"> {fmtPct(llmShare)} of gross</span>}
            </dd>
          </div>
          <div>
            <dt>infrastructure</dt>
            <dd>{fmtUsd(a.infra_cost_usd)}</dd>
          </div>
          <div>
            <dt>trades</dt>
            <dd>
              {a.trade_count}
              <span className="of"> {a.trade_count ? `${fmtPct(a.win_rate)} won` : ""}</span>
            </dd>
          </div>
          <div>
            <dt>lineage record</dt>
            <dd>
              {a.clade_wins}
              <span className="of"> wins, {a.clade_losses} losses</span>
            </dd>
          </div>
        </dl>

        <section aria-labelledby="eq-title">
          <h2 id="eq-title">Equity by epoch</h2>
          <EquityChart agent={a} bundle={bundle} />
        </section>

        {a.origin !== "seed" && (
          <section aria-labelledby="diff-title">
            <h2 id="diff-title">What changed from its parent</h2>
            {a.mutation_summary && <p className="summary">{a.mutation_summary}</p>}
            {a.genome_diff.length > 0 ? (
              <div className="table-scroll">
                <table className="table diff">
                  <thead>
                    <tr>
                      <th scope="col">Gene</th>
                      <th scope="col">Parent</th>
                      <th scope="col">This agent</th>
                    </tr>
                  </thead>
                  <tbody>
                    {a.genome_diff.map((d, i) => (
                      <tr key={i}>
                        <th scope="row"><code>{d.path}</code></th>
                        <td className="diff-from">{show(d.from)}</td>
                        <td className="diff-to">{show(d.to)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="dim">No recorded differences.</p>
            )}
            {origin && (
              <>
                <h3>How it got past the gates</h3>
                <ProposalCard p={origin} byId={byId} base={base} brain={bundle.run.brain} llm={llm} />
              </>
            )}
          </section>
        )}

        <section aria-labelledby="genome-title">
          <h2 id="genome-title">Genome</h2>
          <div className="genome">
            <div>
              <h3>Strategist prompt</h3>
              <blockquote className="prompt">{g.strategist_prompt}</blockquote>
              <p className="dim">
                Checks in every {Math.round(g.strategist_interval_seconds / 60)} minutes. Bandit policies:{" "}
                {g.bandit_policies.length ? g.bandit_policies.map((b) => <code key={b}>{b}</code>).reduce<React.ReactNode[]>((acc, el, i) => (i ? [...acc, ", ", el] : [el]), []) : "none"}.
              </p>
            </div>
            <div>
              <h3>Strategy config</h3>
              <table className="table kv">
                <tbody>
                  {Object.entries(g.strategy_config).map(([k, v]) => (
                    <tr key={k}>
                      <th scope="row"><code>{k}</code></th>
                      <td className="num">{show(v)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <h3>Learned rules</h3>
              {g.learned_rules.length ? (
                <ul className="rules">
                  {g.learned_rules.map((r) => (
                    <li key={r.id}>
                      <span className="rule-conf" aria-label={`confidence ${Math.round(r.confidence * 100)}%`}>
                        <span style={{ width: `${Math.round(r.confidence * 100)}%` }} />
                      </span>
                      {r.text}
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="dim">None yet.</p>
              )}
            </div>
          </div>
        </section>

        <section aria-labelledby="dec-title">
          <h2 id="dec-title">Strategist decisions</h2>
          {decisions.length ? (
            <>
              <p className="section-lede">
                {decisions.length} check-ins, newest first
                {decisions.length > DECISIONS_SHOWN ? ` (the latest ${DECISIONS_SHOWN} are shown)` : ""}. Total strategist
                spend {fmtUsd(decisions.reduce((s, d) => s + d.cost_usd, 0), { digits: decisions.reduce((s, d) => s + d.cost_usd, 0) < 1 ? 3 : 2 })}.
              </p>
              <ol className="decisions">
                {decisions.slice(0, DECISIONS_SHOWN).map((d, i) => (
                  <li key={i}>
                    <p className="dec-meta">
                      <strong>Epoch {d.epoch}</strong>
                      <span className="signal">{d.action_signal.replace(/_/g, " ")}</span>
                      <span className="dim">${d.cost_usd.toFixed(3)}</span>
                      <BrainTag brain={bundle.run.brain} model={d.model} />
                    </p>
                    <blockquote className="reasoning-text">{d.reasoning}</blockquote>
                    <ConfigChanges changes={d.config_changes} />
                  </li>
                ))}
              </ol>
            </>
          ) : (
            <p className="dim">No strategist calls recorded for this agent.</p>
          )}
        </section>

        <section aria-labelledby="kids-title">
          <h2 id="kids-title">Offspring</h2>
          {a.children.length ? (
            <ul className="kids">
              {a.children.map((c) => {
                const k = byId.get(c);
                return (
                  <li key={c}>
                    <AgentLink id={c} byId={byId} base={base} />
                    {k && (
                      <span className="dim">
                        {" "}
                        {k.origin}, epoch {k.birth_epoch}, {fmtUsd(k.net_pnl_usd, { sign: true })}
                      </span>
                    )}
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="dim">No children.</p>
          )}
          {asParent.length > 0 && (
            <>
              <h3>Every offspring proposal it was part of</h3>
              <div className="proposals">
                {asParent.map((p) => (
                  <ProposalCard key={p.id} p={p} byId={byId} base={base} brain={bundle.run.brain} llm={llm} />
                ))}
              </div>
            </>
          )}
        </section>
      </article>
    </>
  );
}
