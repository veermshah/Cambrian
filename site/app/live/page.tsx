import type { Metadata } from "next";
import LivePanel from "@/components/LivePanel";

export const metadata: Metadata = {
  title: "The live swarm",
  description: "Trading agents running now on real prices with pretend money. Watch who is alive, who was born and who died.",
};

export default function Page() {
  return <LivePanel />;
}
