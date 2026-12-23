import type { Metadata } from "next";
import GrowView from "@/views/GrowView";

export const metadata: Metadata = {
  title: "Grow your own swarm",
  description: "Pick a number and evolve a fresh swarm of trading agents in your browser: thirty simulated days in a few seconds.",
};

export default function Page() {
  return <GrowView />;
}
