import type { Metadata } from "next";
import { getDefaultRun } from "@/lib/data";
import View from "@/views/TimelineView";

export const metadata: Metadata = { title: "Timeline", description: "Market regimes, population, diversity, LLM spend, lineage takeover and every event in the run." };

export default function Page() {
  return <View bundle={getDefaultRun()} base="" />;
}
