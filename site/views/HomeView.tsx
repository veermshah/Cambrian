import Link from "next/link";
import AnatomyPlate, { type Label } from "@/components/AnatomyPlate";
import { Balance } from "@/components/Balance";
import { LiveStrip } from "@/components/LivePanel";
import Phylogeny from "@/components/Phylogeny";
import { EngravedTitle, Fig, Plate, Tide } from "@/components/Plate";
import Research from "@/components/Research";
import Specimen from "@/components/Specimen";
import { CHAIN_LABEL, fmtUsd, llmGatesRan, modelLabel, pnlScale } from "@/lib/derive";
import { bodyOf, mutationTints } from "@/lib/genes";
import holdouts from "@/lib/holdouts.json";
import { PLAIN, causeInWords } from "@/lib/plain";
import { treeData } from "@/lib/phylo";
import type { AgentRecord, RunBundle, TaskType } from "@/lib/run-bundle";

const n = (a: AgentRecord, key: string) => Number(a.genome.strategy_config[key]);
/** Where the i-th animal stands around the title on a wide screen: seven above, four down each side, seven below. */
const cell = (i: number) => (i < 7 ? `1 / ${i + 1}` : i < 15 ? `${2 + ((i - 7) >> 1)} / ${i % 2 ? 1 : 7}` : `6 / ${i - 14}`);
const pct = (x: number) => `${Number((x * 100).toFixed(1))}%`;

export default function HomeView({ bundle }: { bundle: RunBundle }) {
  const agents = bundle.agents;
  const byId = new Map(agents.map((a) => [a.id, a]));
  const born = agents.filter((a) => a.origin !== "seed"), dead = agents.filter((a) => a.status === "dead");
  const llm = llmGatesRan(bundle);

  // Everything below is picked from the recorded run, not written by hand.
  const model = agents.find((a) => a.task_type === "momentum" && a.chain === "solana") ?? agents[0];
  const labels: Label[] = [
    { spot: "eye", title: "Its eyes", text: `are the Claude model that advises it, ${modelLabel(model.model)}` },
    { spot: "limb", title: "Each pair of limbs", text: `is a trade it may make in a day: up to ${n(model, "max_daily_trades")}` },
    { spot: "tail", title: "Its tail", text: `is where it gives up: it cuts losses at ${pct(n(model, "stop_loss_per_trade_pct"))}` },
  ];
  const kinds = (["momentum", "cross_chain_yield", "liquidity_provision", "liquidation_hunting"] as TaskType[]).map((task, i) => {
    const chain = i % 2 ? "base" : "solana";
    return { task, agent: agents.find((a) => a.task_type === task && a.chain === chain) ?? agents.find((a) => a.task_type === task) };
  });
  // The shortest life makes the shortest set of books.
  const lost = [...dead].sort((a, b) => a.equity.length - b.equity.length)[0];
  const child = born.find((a) => a.parent_id && Object.keys(mutationTints(byId.get(a.parent_id)!, a)).length > 1) ?? born[0];
  const parent = child && byId.get(child.parent_id!);
  const wins = holdouts.runs.filter((r) => r.evolved > r.founders).length;

  return (
    <>
      <section className="wrap title-plate">
        <Plate>
          <div className="frieze">
            <div className="frieze-title">
              <h1>
                <EngravedTitle text="CAMBRIAN" />
              </h1>
              <p className="tagline">Trading agents that breed, mutate and die.</p>
              <p className="hero-plain">
                A swarm of small programs trades crypto with pretend money. Each one pays its own running costs. The ones
                that keep losing die. The ones that earn have children, a little different from themselves. Nobody picks
                the winners.
              </p>
              <p className="hero-cta">
                <Link href="/live/" className="btn btn-primary">Watch the live swarm</Link>
                <Link href="/grow/" className="btn btn-quiet">Grow your own</Link>
              </p>
            </div>
            {agents.slice(0, 22).map((a, i) => (
              <Link key={a.id} href={`/agents/${a.id}/`} style={{ "--cell": cell(i), "--order": i < 8 ? 0 : 2 } as React.CSSProperties} aria-label={`${a.name}${a.status === "dead" ? ", dead" : ""}`}>
                <Specimen {...bodyOf(a)} dead={a.status === "dead"} faces={i % 2 ? "right" : "left"} />
              </Link>
            ))}
          </div>
        </Plate>
        <p className="under-plate dim">
          The {agents.length} agents of one recorded run. The struck-out ones died. Select any of them to read its life.
        </p>
      </section>

      <LiveStrip />

      <section className="wrap section" aria-labelledby="agent-title">
        <h2 id="agent-title"><Fig n={1}>An agent. Its body is its settings.</Fig></h2>
        <p className="section-lede">
          An agent is a trading program with about a dozen settings, and those settings are its genes. Every animal on this
          site is drawn from them, so two agents that look different will trade differently.
        </p>
        <AnatomyPlate body={bodyOf(model)} labels={labels} name={model.name} />
        <h3 className="kinds-title">There are four ways to make a living.</h3>
        <ul className="kinds">
          {kinds.map(({ task, agent }, i) => (
            <li key={task}>
              {agent && <Specimen {...bodyOf(agent)} className="kind-animal" />}
              <h4><Fig n={i + 2}>{PLAIN[task].title}</Fig></h4>
              <p>{PLAIN[task].text}</p>
            </li>
          ))}
        </ul>
        <p className="key">
          <span className="swab swab-solana" aria-hidden="true" /> {CHAIN_LABEL.solana}
          <span className="swab swab-base" aria-hidden="true" /> {CHAIN_LABEL.base}
          <span className="dim">The colour is the blockchain whose prices it trades on.</span>
        </p>
      </section>

      <Tide />
      <section className="wrap section day" aria-labelledby="day-title">
        <h2 id="day-title">Once a day, the tide comes in</h2>
        <p className="section-lede">
          The agents trade all day by fixed rules. At the end of each day, which the code calls an epoch, five things
          happen.
        </p>
        <ol className="steps">
          {lost && (
            <li>
              <div className="step-art step-books">
                <table className="books">
                  <caption>The books of {lost.name}</caption>
                  <tbody>
                    <tr><td>start</td><td>1000.00</td></tr>
                    {lost.equity.slice(-6).map((e) => <tr key={e.epoch}><td>day {e.epoch}</td><td>{e.equity_usd.toFixed(2)}</td></tr>)}
                  </tbody>
                </table>
              </div>
              <div>
                <h3>The books close</h3>
                <p>
                  Each agent is charged for its trading fees, its rent and any advice it bought from an AI model. What is
                  left is its profit. Doing nothing still costs rent.
                </p>
              </div>
            </li>
          )}
          {lost && (
            <li>
              <div className="step-art"><Specimen {...bodyOf(lost)} dead className="step-animal" label={`${lost.name}, struck out`} /></div>
              <div>
                <h3>The weak die</h3>
                <p>
                  Five losing days in a row, or too deep a fall, and an agent is gone. {lost.name} went on day{" "}
                  {lost.death_epoch}: it {causeInWords(lost.cause_of_death ?? "")}. The lesson of each death is passed on to the living.
                </p>
              </div>
            </li>
          )}
          <li>
            <div className="step-art step-pair">
              {agents.filter((a) => a.children.length > 1).slice(0, 2).map((a) => <Specimen key={a.id} {...bodyOf(a)} className="step-animal" />)}
            </div>
            <div>
              <h3>A parent is chosen</h3>
              <p>
                It is a lottery, weighted by family. A family whose members keep earning gets more tickets, and a new
                family gets the benefit of the doubt.
              </p>
            </div>
          </li>
          {child && parent && (
            <li>
              <div className="step-art step-pair">
                <Specimen {...bodyOf(parent)} className="step-animal" />
                <Specimen {...bodyOf(child)} plain pose={mutationTints(parent, child)} className="step-animal" label={`${child.name}, with the changed parts in ochre`} />
              </div>
              <div>
                <h3>No copy is exact</h3>
                <p>
                  The child starts with its parent&apos;s settings, and a few of them change at random. {child.name} was allowed{" "}
                  {n(child, "max_daily_trades")} trades a day where {parent.name} had {n(parent, "max_daily_trades")}, and cuts its losses at{" "}
                  {pct(n(child, "stop_loss_per_trade_pct"))} instead of {pct(n(parent, "stop_loss_per_trade_pct"))}. Some children have two parents.
                </p>
              </div>
            </li>
          )}
          <li>
            <div className="step-art step-pair">
              <Specimen kind="bull" plain faces="right" className="step-animal" />
              <Specimen kind="bear" plain className="step-animal" />
            </div>
            <div>
              <h3>Five checks before it is born</h3>
              <p>
                It must be new, make sense to a reviewer, survive an argument between a bull and a bear, not lose money on
                past prices, and not trade clearly worse than its parent. In this run {bundle.proposals.length} children were
                proposed and {born.length} were born.
                {!llm && " The two checks that need an AI reviewer were skipped, because this run had no key."}
              </p>
            </div>
          </li>
        </ol>
      </section>

      <section className="wrap section" aria-labelledby="tree-title">
        <h2 id="tree-title"><Fig n={6}>A swarm over {bundle.epochs.length} days.</Fig></h2>
        <p className="section-lede">
          One complete run, recorded. Each line is a life, and a line that branches is a birth. {agents.length - born.length} founders
          started, {born.length} children were born and {dead.length} agents died. The market here is simulated.
        </p>
        <Phylogeny data={treeData(bundle)} base="" scale={pnlScale(agents)} variant="hero" autoplay unit="Day" />
        <p className="under-tree">
          <Link href={`/runs/${bundle.run.id}/`}>Everything about this run</Link>: every trade decision, birth, death and rejected child.
        </p>
      </section>

      <section className="wrap section" aria-labelledby="works-title">
        <h2 id="works-title"><Fig n={7}>Does evolution help? So far, half the time.</Fig></h2>
        <div className="split split-balance">
          <Balance runs={holdouts.runs} />
          <div>
            <p>
              Each weight is one full run. After thirty days of evolution, the survivors and the original founders both
              traded ten more days that neither had seen. The weight sits with whichever side made more.
            </p>
            <p>
              Evolution won {wins} of {holdouts.runs.length}. That is no better than a coin toss, and these are simulated markets, so
              nothing here says you should trade this way.
            </p>
            <p>Any of these runs can be repeated in your browser and checked:</p>
            <table className="table results">
              <thead><tr><th scope="col">Run</th><th scope="col" className="num">Evolved</th><th scope="col" className="num">Founders</th></tr></thead>
              <tbody>
                {holdouts.runs.map((r) => (
                  <tr key={r.seed}>
                    <th scope="row"><Link href={`/grow/?seed=${r.seed}`}>Seed {r.seed}</Link></th>
                    <td className={`num${r.evolved > r.founders ? " best" : ""}`}>{fmtUsd(r.evolved, { sign: true })}</td>
                    <td className={`num${r.evolved <= r.founders ? " best" : ""}`}>{fmtUsd(r.founders, { sign: true })}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="dim fine">Average profit per agent over the ten unseen days, from $1,000 each.</p>
          </div>
        </div>
      </section>

      <Research />
    </>
  );
}
