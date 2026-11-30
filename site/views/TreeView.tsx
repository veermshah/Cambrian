import type { RunBundle } from "@/lib/run-bundle";
import { pnlScale } from "@/lib/derive";
import { treeData } from "@/lib/phylo";
import Phylogeny from "@/components/Phylogeny";
import RunHeader from "@/components/RunHeader";

export default function TreeView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const tree = treeData(bundle);
  const lineages = tree.roots.length;
  const extinct = tree.roots.filter((r) => {
    const fam = tree.agents.filter((a) => {
      let cur: string | null = a.id;
      const byId = new Map(tree.agents.map((x) => [x.id, x]));
      while (cur && byId.get(cur)?.parent) cur = byId.get(cur)!.parent;
      return cur === r;
    });
    return fam.every((a) => a.status === "dead");
  }).length;
  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="wrap section">
        <h1>Family tree</h1>
        <p className="section-lede">
          Each line is one agent&apos;s life, left to right through {tree.epochCount} epochs. It starts where the agent
          was born and ends where it died or where the run ended. Colour tracks its running net P&amp;L, so you can see
          a lineage turn from profit to loss before it dies. {lineages} seed lineages started;{" "}
          {extinct} left no living descendants. Hover a line to light up its ancestors and descendants; select it to
          read its genome.
        </p>
        <Phylogeny data={tree} base={base} scale={pnlScale(bundle.agents)} variant="full" />
      </section>
    </>
  );
}
