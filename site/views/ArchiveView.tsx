import type { RunBundle } from "@/lib/run-bundle";
import { CHAINS, TASKS, modelsIn, pnlScale } from "@/lib/derive";
import ArchiveExplorer from "@/components/ArchiveExplorer";
import RunHeader from "@/components/RunHeader";

export default function ArchiveView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const names: Record<string, { name: string; dead_by: number | null }> = {};
  for (const a of bundle.agents) names[a.id] = { name: a.name, dead_by: a.death_epoch };
  const fits = bundle.archive.flatMap((s) => s.cells.map((c) => c.fitness_usd ?? 0)).map((v) => ({ net_pnl_usd: v }));
  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="wrap section">
        <h1>MAP-Elites archive</h1>
        <p className="section-lede">
          The archive keeps the best agent found so far in every niche: each combination of task, chain and strategist
          model. Parents are drawn from it, so a niche that holds a decent elite keeps getting explored even when another
          niche is winning. Drag through the epochs to watch niches fill and change hands. A dagger marks an elite that
          has since died; its genome stays in the archive.
        </p>
        <ArchiveExplorer
          snapshots={bundle.archive}
          names={names}
          models={modelsIn(bundle)}
          tasks={TASKS}
          chains={CHAINS}
          base={base}
          scale={pnlScale(fits)}
        />
      </section>
    </>
  );
}
