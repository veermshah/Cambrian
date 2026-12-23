# The Cambrian website

A Next.js site with three things to look at:

- **The live swarm** (`/live/`): agents trading now on real prices with pretend money, read from the swarm's
  public feed.
- **Grow your own** (`/grow/`): the project's Go simulator, compiled to WebAssembly, evolving a fresh swarm on the
  visitor's own machine. No server and no AI model is involved, so visitors can never run up a bill.
- **Recorded runs** (`/runs/`): complete evolutions, built into pages from the JSON files in `public/runs/`.

Every animal is drawn in the browser from that agent's own settings (`lib/genes.ts` maps settings to a body,
`lib/engraver/` engraves it, `components/Specimen.tsx` puts it on the page).

## Run locally

Node 20.9 or newer (22 recommended).

```sh
cd site
npm ci
npm run dev        # http://localhost:3000, hot reload
npm run build && npm start
```

To see the live page, set `NEXT_PUBLIC_LIVE_FEED_URL` to a swarm's `/public/live` address, for example
`http://localhost:8080/public/live` for one running on your machine.

After changing the simulator or the trading code, run `make wasm` in the repository root and commit the result.

## How bundles are loaded

- `public/runs/index.json` lists the runs:
  `{ "runs": [{ "id", "title", "file", "created_at", "mode", "brain" }] }`.
  The site sorts by `created_at`, newest first. The newest run is the default.
- Each `file` is one run bundle. The shape is defined in `lib/run-bundle.ts`
  and must match `internal/sim/bundle.go` on the Go side. `schema_version`
  must be `1`.
- `lib/data.ts` reads these files from disk during `next build` (server
  components only).
- Routes:
  - The default run lives at the top level: `/tree/`, `/leaderboard/`,
    `/archive/`, `/timeline/`, `/holdout/`, `/agents/<agent id>/`.
  - Every run, including the default, is also available under
    `/runs/<run id>/...`, and `/runs/` lists them all.

Every page shows how its run was produced: `run.mode` ("Simulated market" or
"Live devnet"), `run.brain` ("Brain: Claude" or "Brain: offline stand-in") and
`run.market_source`. Runs with an offline brain get a notice above the content. Strategist
reasoning is always tagged with whether it came from Claude or the offline
stand-in.

## Add a new run

1. Produce a bundle with the simulator, for example `go run ./cmd/sim ...`.
2. Copy it into `site/public/runs/`, e.g. `public/runs/sim-42.json`.
3. Add an entry to `public/runs/index.json`:

   ```json
   {
     "id": "sim-42",
     "title": "Seed 42: thirty days",
     "file": "sim-42.json",
     "created_at": "2026-12-01T12:00:00Z",
     "mode": "simulation",
     "brain": "claude"
   }
   ```

   The `id` becomes the URL segment, so keep it URL-safe. The newest
   `created_at` supplies the agents on the front page.
4. `npm run build` and commit.

To drop a run, delete its file and its index entry. At least one run must be listed.

## Deploy on Vercel

Import the repository with `site` as the root directory; everything else is the default.

| Variable | What for |
|---|---|
| `NEXT_PUBLIC_LIVE_FEED_URL` | The swarm's `/public/live` address. Without it the live page and its links are left out. |
| `NEXT_PUBLIC_SITE_URL` | Optional. Absolute address for share images on a custom domain. |

Two small routes run on the server. `/api/live` keeps the last snapshot of the feed, so the live page has something to
show while the swarm's free host wakes up. `/api/wake` is called by the cron in `vercel.json` every ten minutes from
13:00 to midnight UTC, which keeps that host awake without using up the free database's monthly hours.

## Layout of the code

- `app/` routes. Page files are thin; each renders a view with a bundle and a
  base path.
- `views/` one component per page (overview, tree, leaderboard, archive,
  timeline, held-out test, agent).
- `components/` the interactive pieces (`Phylogeny`, `Leaderboard`,
  `ArchiveExplorer`, `EventFeed` are client components) and static SVG charts
  (`charts.tsx`, rendered at build time).
- `lib/phylo.ts` the family-tree layout: one lifeline per agent, children
  stacked under their parent latest-born first so links never cross.
- `lib/derive.ts` formatting, the shared profit/loss colour scale and labels.
