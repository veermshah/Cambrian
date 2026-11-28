import type { Metadata } from "next";
import { getDefaultRun } from "@/lib/data";
import View from "@/views/LeaderboardView";

export const metadata: Metadata = { title: "Leaderboard", description: "Every agent ranked by net P&L after paying for its own LLM calls." };

export default function Page() {
  return <View bundle={getDefaultRun()} base="" />;
}
