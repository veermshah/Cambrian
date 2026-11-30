// Build-time loading of run bundles from public/runs. Server only: this
// reads the filesystem, so it runs during `next build` and never ships to
// the browser.
import "server-only";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import type { RunBundle } from "./run-bundle";

export interface RunIndexEntry {
  id: string;
  title: string;
  file: string;
  created_at: string;
  mode: RunBundle["run"]["mode"];
  brain: RunBundle["run"]["brain"];
}

const RUNS_DIR = join(process.cwd(), "public", "runs");
const cache = new Map<string, RunBundle>();
let indexCache: RunIndexEntry[] | null = null;

export function getRunIndex(): RunIndexEntry[] {
  if (indexCache) return indexCache;
  const raw = JSON.parse(readFileSync(join(RUNS_DIR, "index.json"), "utf8")) as { runs: RunIndexEntry[] };
  if (!raw.runs?.length) throw new Error("public/runs/index.json lists no runs");
  // Newest first, whatever order the file is in.
  indexCache = [...raw.runs].sort((a, b) => (a.created_at < b.created_at ? 1 : a.created_at > b.created_at ? -1 : 0));
  return indexCache;
}

export function getDefaultRunId(): string {
  return getRunIndex()[0].id;
}

export function getRun(id: string): RunBundle {
  const hit = cache.get(id);
  if (hit) return hit;
  const entry = getRunIndex().find((r) => r.id === id);
  if (!entry) throw new Error(`run ${id} is not in public/runs/index.json`);
  const bundle = JSON.parse(readFileSync(join(RUNS_DIR, entry.file), "utf8")) as RunBundle;
  if (bundle.schema_version !== 1) throw new Error(`run ${id}: unsupported schema_version ${bundle.schema_version}`);
  cache.set(id, bundle);
  return bundle;
}

export function getDefaultRun(): RunBundle {
  return getRun(getDefaultRunId());
}

/** Route prefix for a run's pages: "" for the default run, /runs/<id> otherwise. */
export function basePathFor(id: string): string {
  return id === getDefaultRunId() ? "" : `/runs/${id}`;
}
