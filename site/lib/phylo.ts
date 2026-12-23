// Phylogeny layout: one horizontal lifeline per agent, time on the x axis.
//
// Children are stacked directly under their parent, latest-born first, so a
// connector from the parent down to an earlier-born child only passes rows
// whose lifelines start further right. That keeps the drawing free of
// crossings without a force layout.
import type { AgentRecord, RunBundle } from "./run-bundle";

export interface TreeAgent {
  id: string;
  name: string;
  parent: string | null;
  second: string | null;
  origin: AgentRecord["origin"];
  gen: number;
  born: number;
  died: number | null;
  status: AgentRecord["status"];
  net: number;
  task: AgentRecord["task_type"];
  chain: AgentRecord["chain"];
  model: string;
  summary: string | null;
  cause: string | null;
  /** Cumulative net P&L at the end of each epoch alive, as [epoch, usd]. */
  track: [number, number][];
}

export interface TreeEpoch {
  epoch: number;
  regime: string;
  alive: number;
  born: number;
  died: number;
}

export interface TreeData {
  agents: TreeAgent[];
  epochs: TreeEpoch[];
  epochCount: number;
  rows: Record<string, number>;
  roots: string[];
}

// Equity points are absolute dollars. Starting capital is the last point
// minus final net P&L, so cumulative net at each epoch is equity - start.
function netTrack(a: AgentRecord): [number, number][] {
  if (!a.equity.length) return [];
  const start = a.equity[a.equity.length - 1].equity_usd - a.net_pnl_usd;
  return a.equity.map((p) => [p.epoch, Math.round((p.equity_usd - start) * 100) / 100]);
}

export function treeData(bundle: RunBundle): TreeData {
  const agents: TreeAgent[] = bundle.agents.map((a) => ({
    id: a.id,
    name: a.name,
    parent: a.parent_id,
    second: a.second_parent_id,
    origin: a.origin,
    gen: a.generation,
    born: a.birth_epoch,
    died: a.death_epoch,
    status: a.status,
    net: a.net_pnl_usd,
    task: a.task_type,
    chain: a.chain,
    model: a.model,
    summary: a.mutation_summary,
    cause: a.cause_of_death,
    track: netTrack(a),
  }));
  const epochs: TreeEpoch[] = bundle.epochs.map((e) => ({
    epoch: e.epoch,
    regime: e.regime,
    alive: e.alive,
    born: e.born.length,
    died: e.died.length,
  }));
  const epochCount = Math.max(bundle.run.epoch_count, ...bundle.epochs.map((e) => e.epoch), 1);
  return { agents, epochs, epochCount, ...layout(agents) };
}

/** Which row each agent's line sits on, and the founders in order. */
export function layout(agents: TreeAgent[]): Pick<TreeData, "rows" | "roots"> {
  const ids = new Set(agents.map((a) => a.id));
  const kids = new Map<string, TreeAgent[]>();
  const roots: TreeAgent[] = [];
  for (const a of agents) {
    if (a.parent && ids.has(a.parent)) {
      const list = kids.get(a.parent) ?? [];
      list.push(a);
      kids.set(a.parent, list);
    } else roots.push(a);
  }
  const size = new Map<string, number>();
  const count = (a: TreeAgent): number => {
    const n = 1 + (kids.get(a.id) ?? []).reduce((s, c) => s + count(c), 0);
    size.set(a.id, n);
    return n;
  };
  roots.forEach(count);
  // Biggest clades first so the eye lands on where evolution happened.
  roots.sort((a, b) => (size.get(b.id)! - size.get(a.id)!) || a.id.localeCompare(b.id));

  const rows: Record<string, number> = {};
  let row = 0;
  const place = (a: TreeAgent) => {
    rows[a.id] = row++;
    const children = [...(kids.get(a.id) ?? [])].sort((p, q) => q.born - p.born || q.id.localeCompare(p.id));
    children.forEach(place);
  };
  roots.forEach(place);
  return { rows, roots: roots.map((r) => r.id) };
}

/** Ancestors (by both parents) and descendants of an agent, for hover highlighting. */
export function relatives(id: string, agents: TreeAgent[]): Set<string> {
  const byId = new Map(agents.map((a) => [a.id, a]));
  const out = new Set<string>([id]);
  const up = [id];
  while (up.length) {
    const a = byId.get(up.pop()!);
    if (!a) continue;
    for (const p of [a.parent, a.second]) if (p && !out.has(p)) { out.add(p); up.push(p); }
  }
  const down = [id];
  const childrenOf = new Map<string, string[]>();
  for (const a of agents) for (const p of [a.parent, a.second]) if (p) childrenOf.set(p, [...(childrenOf.get(p) ?? []), a.id]);
  const seen = new Set<string>([id]);
  while (down.length) {
    for (const c of childrenOf.get(down.pop()!) ?? []) if (!seen.has(c)) { seen.add(c); out.add(c); down.push(c); }
  }
  return out;
}
