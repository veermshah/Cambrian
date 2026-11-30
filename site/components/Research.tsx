const WORK: { title: string; href: string; idea: string; here: string }[] = [
  {
    title: "Huxley-Gödel Machine",
    href: "https://arxiv.org/abs/2510.21614",
    idea: "Choose which self-improving agent to expand by how well its descendants do, not by its own benchmark score.",
    here: "Parents are drawn by Thompson sampling on each lineage's win and loss record.",
  },
  {
    title: "Darwin Gödel Machine",
    href: "https://arxiv.org/abs/2505.22954",
    idea: "Keep an open-ended archive of agent variants and let any of them, not only the best, become a parent.",
    here: "Dead agents stay in the archive and in the tree; selection draws from the whole archive.",
  },
  {
    title: "MAP-Elites and quality-diversity search",
    href: "https://arxiv.org/abs/1504.04909",
    idea: "Keep the best solution found in each cell of a behaviour grid, so the search covers many niches instead of one peak.",
    here: "The archive is a grid of task, chain and model; each cell holds its best agent.",
  },
  {
    title: "ShinkaEvolve",
    href: "https://arxiv.org/abs/2509.19349",
    idea: "LLM-driven program evolution that spends fewer evaluations by rejecting candidates too similar to what already exists.",
    here: "Offspring face a novelty gate before any LLM or backtest money is spent on them.",
  },
  {
    title: "GEPA: reflective prompt evolution",
    href: "https://arxiv.org/abs/2507.19457",
    idea: "Improve prompts by having a model reflect in plain language on execution traces, then mutate the prompt.",
    here: "Strategist prompts are part of the genome, and the strategist reflects on its own trades each check-in.",
  },
  {
    title: "ReasoningBank",
    href: "https://arxiv.org/abs/2509.25140",
    idea: "Distil reusable strategies from an agent's successes and failures into a shared memory.",
    here: "Every death gets a postmortem, and its lesson is handed to the living.",
  },
  {
    title: "LiveTradeBench",
    href: "https://arxiv.org/abs/2511.03628",
    idea: "Evaluate LLM trading agents on live markets rather than on static question sets.",
    here: "Cambrian judges agents only on trading outcomes, net of their own inference bill.",
  },
  {
    title: "Agent Market Arena",
    href: "https://arxiv.org/abs/2510.11695",
    idea: "Run LLM trading agents side by side in live markets and compare agent designs as well as backbone models.",
    here: "Evolution searches over the agent design around the model, with the model as one gene among many.",
  },
];

export default function Research() {
  return (
    <section className="wrap section research" aria-labelledby="research-title">
      <h2 id="research-title">Where the ideas come from</h2>
      <p className="section-lede">
        Recent work on self-improving agents and on LLM trading points the same way: the scaffolding around a model
        decides a lot of what it can do. Cambrian treats that scaffolding as something to evolve. These are the papers
        it borrows from.
      </p>
      <ul className="refs">
        {WORK.map((w) => (
          <li key={w.title}>
            <a href={w.href} className="ref-title">
              {w.title}
            </a>
            <p>{w.idea}</p>
            <p className="ref-here">
              <span className="dim">In Cambrian:</span> {w.here}
            </p>
          </li>
        ))}
      </ul>
    </section>
  );
}
