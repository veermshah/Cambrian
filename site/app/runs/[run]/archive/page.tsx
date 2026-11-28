import type { Metadata } from "next";
import { getRun, getRunIndex } from "@/lib/data";
import View from "@/views/ArchiveView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: `MAP-Elites archive, ${getRun(run).run.title}`, description: "The best agent in each task, chain and model niche, epoch by epoch." };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <View bundle={getRun(run)} base={`/runs/${run}`} />;
}
