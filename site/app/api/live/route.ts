// The last snapshot of the live swarm. The swarm's free host sleeps when
// nobody visits and takes a minute to wake, so visitors first get this
// cached copy, with its own timestamp, while the page asks the host itself.
// If a refresh fails, Next keeps serving the last good one.
export const dynamic = "force-static";
export const revalidate = 120;
export const maxDuration = 60;

export async function GET() {
  const url = process.env.NEXT_PUBLIC_LIVE_FEED_URL;
  // A build must not wait for, or fail on, a sleeping host.
  if (!url || process.env.NEXT_PHASE === "phase-production-build") return Response.json({}, { status: 200 });
  const res = await fetch(url, { cache: "no-store", signal: AbortSignal.timeout(50_000) });
  if (!res.ok) throw new Error(`live feed answered ${res.status}`);
  return Response.json(await res.json());
}
