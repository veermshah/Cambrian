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
        <h1>A champion for every niche</h1>
        <p className="section-lede">
          A niche is one way of trading, on one chain, with one adviser. The archive remembers the best agent each niche
          has ever had, and parents are drawn from it, so a niche keeps being explored even while another is winning.
          Drag through the days to watch niches fill and change hands. A dagger marks a champion that has since died. The
          method is called MAP-Elites.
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
