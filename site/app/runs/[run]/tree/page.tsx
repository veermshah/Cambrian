import type { Metadata } from "next";
import { getRun, getRunIndex } from "@/lib/data";
import View from "@/views/TreeView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: `Family tree, ${getRun(run).run.title}`, description: "Every agent in the run as a lifeline: births, deaths, mutations and crossovers over time." };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <View bundle={getRun(run)} base={`/runs/${run}`} />;
}
