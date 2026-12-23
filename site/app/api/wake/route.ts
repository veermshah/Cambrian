// Called by the Vercel cron in vercel.json. The swarm runs on a free host
// that sleeps after 15 idle minutes; a request every ten keeps it trading
// from 13:00 to midnight UTC. That window fits inside the free database's
// monthly compute hours, which is why it is not all day.
export const dynamic = "force-dynamic";
export const maxDuration = 60;

export async function GET() {
  const feed = process.env.NEXT_PUBLIC_LIVE_FEED_URL;
  if (!feed) return Response.json({ awake: false, reason: "no live feed configured" });
  try {
    const res = await fetch(new URL("/healthz", feed), { cache: "no-store", signal: AbortSignal.timeout(55_000) });
    return Response.json({ awake: res.ok });
  } catch {
    // The request still wakes the host, even when it answers too late for us.
    return Response.json({ awake: false, reason: "still waking" });
  }
}
