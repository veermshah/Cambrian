import type { Metadata } from "next";
import { getRun, getRunIndex } from "@/lib/data";
import View from "@/views/TimelineView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: `Timeline, ${getRun(run).run.title}`, description: "Market regimes, population, diversity, LLM spend, lineage takeover and every event in the run." };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <View bundle={getRun(run)} base={`/runs/${run}`} />;
}
