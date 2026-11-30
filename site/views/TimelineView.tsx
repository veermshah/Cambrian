import type { RunBundle } from "@/lib/run-bundle";
import { EpochMinis, MarketChart, MullerPlot } from "@/components/charts";
import EventFeed from "@/components/EventFeed";
import RunHeader from "@/components/RunHeader";

export default function TimelineView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const regimes: Record<number, string> = {};
  for (const e of bundle.epochs) regimes[e.epoch] = e.regime;
  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="wrap section">
        <h1>Timeline</h1>
        <p className="section-lede">
          The market the swarm lived through, how the population responded, and every birth, death and rejection in
          order. Background shading marks the market regime in each epoch.
        </p>
        <h2>Market</h2>
        <MarketChart bundle={bundle} />
        <h2>Population</h2>
        <EpochMinis bundle={bundle} />
        <h2>Which lineages took over</h2>
        <MullerPlot bundle={bundle} base={base} />
        <h2 id="events">Events</h2>
        <EventFeed events={bundle.events} base={base} regimes={regimes} />
      </section>
    </>
  );
}
