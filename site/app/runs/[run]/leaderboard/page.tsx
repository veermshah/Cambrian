import type { Metadata } from "next";
import { getRun, getRunIndex } from "@/lib/data";
import View from "@/views/LeaderboardView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: `Leaderboard, ${getRun(run).run.title}`, description: "Every agent ranked by net P&L after paying for its own LLM calls." };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <View bundle={getRun(run)} base={`/runs/${run}`} />;
}
