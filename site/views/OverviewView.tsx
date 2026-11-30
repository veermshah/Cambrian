import Link from "next/link";
import type { RunBundle } from "@/lib/run-bundle";
import { fmtInt, fmtUsd, headline, modelLabel, pnlScale, TASK_LABEL, CHAIN_LABEL } from "@/lib/derive";
import { treeData } from "@/lib/phylo";
import Phylogeny from "@/components/Phylogeny";
import RunHeader, { SampleNotice } from "@/components/RunHeader";
import { HoldoutBars } from "@/components/HoldoutBars";
import { GateFunnel } from "@/components/GateFunnel";
import Research from "@/components/Research";
import LivePanel from "@/components/LivePanel";
import { ReasoningCard } from "@/components/ReasoningCard";

export default function OverviewView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const h = headline(bundle);
  const tree = treeData(bundle);
  // The pitch is computed from the bundle so it stays true for every run.
  const days = (bundle.run.epoch_count * bundle.run.epoch_hours) / 24;
  const span = Number.isInteger(days) ? `${days} days` : `${bundle.run.epoch_count} epochs`;
  const pitch = `${h.lived} trading agents. ${span}. They breed, compete, and ${h.deaths > 0 ? "die" : "survive"}.`;
  const scale = pnlScale(bundle.agents);
  const byId = new Map(bundle.agents.map((a) => [a.id, a]));

  // A decision worth reading: the largest config change by the best surviving agent.
  const best = [...bundle.agents].filter((a) => a.status !== "dead").sort((a, b) => b.net_pnl_usd - a.net_pnl_usd)[0];
  const featured =
    [...bundle.decisions].reverse().find((d) => d.agent_id === best?.id && Object.keys(d.config_changes).length > 0) ??
    bundle.decisions[bundle.decisions.length - 1];
  const fallen = [...bundle.agents].filter((a) => a.obituary).sort((a, b) => (b.death_epoch ?? 0) - (a.death_epoch ?? 0))[0];
  const fallenLesson = fallen ? bundle.lessons.find((l) => l.agent_id === fallen.id) : undefined;

  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="hero wrap" aria-labelledby="hero-title">
        <div className="hero-top">
        <h1 id="hero-title" className="pitch">
          {pitch}
        </h1>
        <p className="hero-cta">
          <Link href={`${base}/tree/`} className="btn btn-primary">
            Explore the family tree
          </Link>
          <a href="https://github.com/veermshah/Cambrian" className="btn btn-quiet">
            Read the code on GitHub
          </a>
        </p>
        </div>
        <SampleNotice bundle={bundle} />
        <Phylogeny data={tree} base={base} scale={scale} variant="hero" autoplay />
        <p className="lede">
          Evolve the harness, not the model. Each agent is a genome: a task, a chain, a Claude model as its strategist,
          and the settings it trades with. It pays for its own thinking out of what it earns. Every epoch the losers
          die, the winners reproduce, and each offspring has to get past five gates before it touches capital.
        </p>
        <dl className="ledger">
          <div>
            <dt>agents lived</dt>
            <dd>{fmtInt(h.lived)}</dd>
          </div>
          <div>
            <dt>died</dt>
            <dd>{fmtInt(h.deaths)}</dd>
          </div>
          <div>
            <dt>deepest generation</dt>
            <dd>{h.maxGen}</dd>
          </div>
          <div>
            <dt>born by crossover</dt>
            <dd>{h.crossovers}</dd>
          </div>
          <div>
            <dt>offspring rejected at a gate</dt>
            <dd>
              {h.rejected}
              <span className="of"> of {h.proposals}</span>
            </dd>
          </div>
          <div>
            <dt>{bundle.run.brain === "claude" ? "spent on LLM calls" : "LLM cost at list price, estimated"}</dt>
            <dd>{fmtUsd(bundle.run.llm_spend_usd, { digits: bundle.run.llm_spend_usd < 100 ? 2 : 0 })}</dd>
          </div>
        </dl>
      </section>

      {/* The live swarm is not part of any recorded run, so only the front page shows it. */}
      {base === "" && <LivePanel />}

      <section className="band" aria-labelledby="holdout-title">
        <div className="wrap split">
          <div>
            <h2 id="holdout-title">Tested on a market it never saw</h2>
            <p>
              Evolution only ever saw the first {bundle.run.epoch_count} epochs. Afterwards the final population and the
              untouched seed generation each traded a sealed window once, with the same capital, and nothing was tuned on
              the result.
            </p>
            <p>
              <Link href={`${base}/holdout/`}>How the held-out test works</Link>
            </p>
          </div>
          <HoldoutBars bundle={bundle} />
        </div>
      </section>

      <section className="wrap section" aria-labelledby="loop-title">
        <h2 id="loop-title">One epoch</h2>
        <p className="section-lede">
          Two loops run at different speeds. A fast, deterministic loop trades every few seconds. A slow loop asks each
          agent&apos;s Claude strategist to read its recent results and adjust its own settings. Once per epoch the
          orchestrator steps in:
        </p>
        <ol className="loop">
          <li>
            <h3>Settle</h3>
            <p>Each agent&apos;s P&amp;L is booked net of its own LLM, RPC and infrastructure costs. Thinking is not free.</p>
          </li>
          <li>
            <h3>Cull</h3>
            <p>Agents that breach a loss limit or keep losing are paused or killed by a fixed rule, not by an LLM.</p>
          </li>
          <li>
            <h3>Pick parents</h3>
            <p>
              Parents come from a MAP-Elites archive of niches. Thompson sampling over each lineage&apos;s record
              favours families whose descendants keep winning, not just the current leader.
            </p>
          </li>
          <li>
            <h3>Breed</h3>
            <p>A parent&apos;s genome is mutated, or two parents are crossed over module by module.</p>
          </li>
          <li>
            <h3>Gate</h3>
            <p>
              Offspring must be novel, pass an LLM quality check, survive a bull and bear debate, stay profitable in a backtest, and not
              do clearly worse than its parent.
            </p>
          </li>
          <li>
            <h3>Learn from the dead</h3>
            <p>Each death gets an LLM postmortem. Its one-line lesson is shared with every living agent.</p>
          </li>
        </ol>
        <GateFunnel bundle={bundle} base={base} />
      </section>

      <section className="wrap section" aria-labelledby="minds-title">
        <h2 id="minds-title">What the strategists said</h2>
        <div className="split">
          {featured && (
            <ReasoningCard
              decision={featured}
              agentName={byId.get(featured.agent_id)?.name ?? featured.agent_id}
              href={`${base}/agents/${featured.agent_id}/`}
              brain={bundle.run.brain}
              context={(() => {
                const a = byId.get(featured.agent_id);
                return a ? `${TASK_LABEL[a.task_type]} on ${CHAIN_LABEL[a.chain]}, ${modelLabel(a.model)}` : "";
              })()}
            />
          )}
          {fallen && (
            <article className="obit">
              <p className="obit-head">
                <span className="dagger big" aria-hidden="true">†</span>{" "}
                <Link href={`${base}/agents/${fallen.id}/`}>{fallen.name}</Link>
                <span className="dim">, died in epoch {fallen.death_epoch}</span>
              </p>
              <p className="obit-text">{fallen.obituary}</p>
              {fallenLesson && (
                <p className="lesson">
                  <span className="dim">Lesson passed to the living:</span> {fallenLesson.text}
                </p>
              )}
            </article>
          )}
        </div>
      </section>

      <Research />
    </>
  );
}

