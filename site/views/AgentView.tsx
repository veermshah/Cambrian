import Link from "next/link";
import type { AgentRecord, OffspringProposal, RunBundle } from "@/lib/run-bundle";
import { CHAIN_LABEL, fmtGene, fmtPct, fmtUsd, llmGatesRan, modelLabel, pnlColor, pnlScale } from "@/lib/derive";
import { EquityChart } from "@/components/charts";
import { GATES } from "@/components/GateFunnel";
import Changes from "@/components/Changes";
import Specimen from "@/components/Specimen";
import { anatomy, bodyOf, mutationTints } from "@/lib/genes";
import { PLAIN, causeInWords } from "@/lib/plain";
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
          <strong>Day {p.epoch}</strong>, {p.method}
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
  const parent = a.parent_id ? byId.get(a.parent_id) : undefined;
  const llmShare = a.gross_pnl_usd > 0 ? a.llm_cost_usd / a.gross_pnl_usd : null;
  const llm = llmGatesRan(bundle);
  // A tenth of every profitable day is swept into the treasury that pays for births.
  const pot = a.gross_pnl_usd - a.llm_cost_usd - a.infra_cost_usd - a.net_pnl_usd;

  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <article className="wrap section agent">
        <header className="agent-head">
          <p className="crumb">
            <Link href={`${base}/tree/`}>Family tree</Link> <span aria-hidden="true">/</span> {a.id}
          </p>
          <div className="agent-plate">
            <Specimen
              {...bodyOf(a)}
              alive
              dead={a.status === "dead"}
              pose={parent ? mutationTints(parent, a) : undefined}
              label={`${a.name}, engraved from its settings${a.status === "dead" ? " and struck out" : ""}`}
              className="agent-animal"
            />
            <div>
              <h1 className={a.status === "dead" ? "is-dead" : undefined}>
                {a.status === "dead" && <span className="dagger" aria-hidden="true">† </span>}
                {a.name}
              </h1>
              <p className="agent-sub">
                {PLAIN[a.task_type].title} on {CHAIN_LABEL[a.chain]}. {PLAIN[a.task_type].text}
              </p>
              <p>
                {parent ? (
                  <>
                    Born on day {a.birth_epoch} to <AgentLink id={a.parent_id} byId={byId} base={base} />
                    {a.second_parent_id && (
                      <>
                        {" "}and <AgentLink id={a.second_parent_id} byId={byId} base={base} />
                      </>
                    )}
                    , {a.generation === 1 ? "one generation" : `${a.generation} generations`} from the founders.{" "}
                  </>
                ) : (
                  <>One of the founders. </>
                )}
                {a.status === "dead" ? (
                  <span className="neg">
                    Died on day {a.death_epoch}: it {causeInWords(a.cause_of_death ?? "")}.
                  </span>
                ) : (
                  "Alive at the end."
                )}
              </p>
              <dl className="traits">
                {anatomy(a).map((t) => (
                  <div key={t.part}>
                    <dt>{t.part}</dt>
                    <dd>{t.means}</dd>
                  </div>
                ))}
              </dl>
              {parent && Object.keys(mutationTints(parent, a)).length > 0 && <p className="dim">The parts in ochre are where it differs most from its parent.</p>}
            </div>
          </div>
        </header>

        {a.status === "dead" && (
          <section className="obit wide" aria-labelledby="obit-title">
            <h2 id="obit-title">How it died</h2>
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
            <dt>profit after its own costs</dt>
            <dd style={{ color: pnlColor(a.net_pnl_usd, scale) }}>{fmtUsd(a.net_pnl_usd, { sign: true })}</dd>
          </div>
          <div>
            <dt>made by trading</dt>
            <dd>{fmtUsd(a.gross_pnl_usd, { sign: true })}</dd>
          </div>
          <div>
            <dt>paid for advice</dt>
            <dd>
              {fmtUsd(a.llm_cost_usd)}
              {llmShare !== null && <span className="of"> {fmtPct(llmShare)} of that</span>}
            </dd>
          </div>
          <div>
            <dt>trading fees and rent</dt>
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
            <dt>put in the common pot that funds children</dt>
            <dd>{fmtUsd(Math.max(0, pot))}</dd>
          </div>
        </dl>

        <section aria-labelledby="eq-title">
          <h2 id="eq-title">Its money, day by day</h2>
          <EquityChart agent={a} bundle={bundle} />
        </section>

        {a.origin !== "seed" && (
          <section aria-labelledby="diff-title">
            <h2 id="diff-title">What is different from its parent</h2>
            {a.genome_diff.length > 0 ? (
              <Changes diff={a.genome_diff} />
            ) : (
              <p className="dim">No recorded differences.</p>
            )}
            {origin && (
              <>
                <h3>How it passed the checks</h3>
                <ProposalCard p={origin} byId={byId} base={base} brain={bundle.run.brain} llm={llm} />
              </>
            )}
          </section>
        )}

        <section aria-labelledby="genome-title">
          <h2 id="genome-title">All of its genes</h2>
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
          <h2 id="dec-title">What its adviser said</h2>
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
                      <strong>Day {d.epoch}</strong>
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
          <h2 id="kids-title">Children</h2>
          <p className="section-lede">
            Its family has had {a.clade_wins} good days and {a.clade_losses} bad ones, which sets its odds of being picked as a parent.
          </p>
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
              <h3>Every child it was asked to have</h3>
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
