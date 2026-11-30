import type { Metadata } from "next";
import { notFound } from "next/navigation";
import LivePanel from "@/components/LivePanel";

export const metadata: Metadata = process.env.NEXT_PUBLIC_LIVE_FEED_URL
  ? {
      title: "Live now",
      description: "The running Cambrian swarm: living agents, the leaderboard and the latest death, refreshed every 30 seconds.",
    }
  : { title: "No such page", robots: { index: false } };

export default function LivePage() {
  // Without a feed URL at build time there is nothing to show here.
  if (!process.env.NEXT_PUBLIC_LIVE_FEED_URL) notFound();
  return (
    <>
      <LivePanel full />
      <section className="wrap">
        <p className="section-lede">
          This page reads the swarm&apos;s public status endpoint every 30 seconds while it is open. Recorded runs, with the
          full family tree and held-out test, are on the <a href="/">front page</a> and the <a href="/runs/">runs page</a>.
        </p>
      </section>
    </>
  );
}
