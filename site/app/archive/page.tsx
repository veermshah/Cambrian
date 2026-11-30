import type { Metadata } from "next";
import { getDefaultRun } from "@/lib/data";
import View from "@/views/ArchiveView";

export const metadata: Metadata = { title: "MAP-Elites archive", description: "The best agent in each task, chain and model niche, epoch by epoch." };

export default function Page() {
  return <View bundle={getDefaultRun()} base="" />;
}
