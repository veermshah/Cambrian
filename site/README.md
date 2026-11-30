# Cambrian showcase site

A static Next.js site that renders Cambrian run bundles: the family tree of every
agent, the leaderboard, the MAP-Elites archive, the event timeline and the sealed
held-out test. It has no server, no backend, no analytics and no API keys. Every
page is generated at build time from JSON files in `public/runs/`.

## Run locally

Node 20.9 or newer (22 recommended).

```sh
cd site
npm ci
npm run dev        # http://localhost:3000, hot reload
npm run build      # static export into site/out
npx serve out      # preview the exported site
```

`npm run typecheck` runs `tsc --noEmit`.

## How bundles are loaded

- `public/runs/index.json` lists the runs:
  `{ "runs": [{ "id", "title", "file", "created_at", "mode", "brain" }] }`.
  The site sorts by `created_at`, newest first. The newest run is the default.
- Each `file` is one run bundle. The shape is defined in `lib/run-bundle.ts`
  and must match `internal/sim/bundle.go` on the Go side. `schema_version`
  must be `1`.
- `lib/data.ts` reads these files from disk during `next build` (server
  components only). Nothing is fetched in the browser.
- Routes:
  - The default run lives at the top level: `/`, `/tree/`, `/leaderboard/`,
    `/archive/`, `/timeline/`, `/holdout/`, `/agents/<agent id>/`.
  - Every run, including the default, is also available under
    `/runs/<run id>/...`, and `/runs/` lists them all.

Every page shows how its run was produced: `run.mode` ("Simulated market" or
"Live devnet"), `run.brain` ("Brain: Claude" or "Brain: offline stand-in") and
`run.market_source`. Runs whose notes or title mark them as generated sample
data, and runs with an offline brain, get a notice above the content. Strategist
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
   `created_at` becomes the front page.
4. `npm run build` and commit.

To drop a run, delete its file and its index entry. At least one run must be listed.

## Sample data

`scripts/make-sample.mjs` writes `public/runs/sample.json`, a deterministic,
clearly labelled fake run for layout work (title "Sample data (layout
preview)", brain "offline", notes say it is not a real run). Regenerate it with
`npm run sample`; set `SAMPLE_SEED` to try another random seed. It never
overwrites other runs in `index.json`. Remove it from `index.json` once real
runs exist if you don't want it listed.

## Deploy on Vercel

Import the repository and set:

| Setting | Value |
|---|---|
| Root directory | `site` |
| Framework preset | Next.js |
| Install command | `npm ci` (default) |
| Build command | `npm run build` (default) |
| Output | static export (`output: "export"` in `next.config.ts`, written to `site/out`) |

No environment variables are required. Optionally set `NEXT_PUBLIC_SITE_URL`
(for example `https://cambrian.example.com`) so Open Graph image URLs are
absolute on a custom domain; on Vercel the production URL is used automatically.

The export is plain HTML, CSS and JS, so it also works on any static host:
upload `site/out`.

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
