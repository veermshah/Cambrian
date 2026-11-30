import type { RunBundle } from "@/lib/run-bundle";
import { modelsIn, pnlScale } from "@/lib/derive";
import Leaderboard, { type BoardRow } from "@/components/Leaderboard";
import RunHeader from "@/components/RunHeader";

export default function LeaderboardView({ bundle, base }: { bundle: RunBundle; base: string }) {
  const rows: BoardRow[] = bundle.agents.map((a) => ({
    id: a.id,
    name: a.name,
    status: a.status,
    task: a.task_type,
    chain: a.chain,
    model: a.model,
    gen: a.generation,
    origin: a.origin,
    born: a.birth_epoch,
    died: a.death_epoch,
    net: a.net_pnl_usd,
    gross: a.gross_pnl_usd,
    llm: a.llm_cost_usd,
    trades: a.trade_count,
    winRate: a.win_rate,
    children: a.children.length,
  }));
  return (
    <>
      <RunHeader bundle={bundle} base={base} />
      <section className="wrap section">
        <h1>Leaderboard</h1>
        <p className="section-lede">
          Every agent that ever lived, ranked by net P&amp;L: what it made trading minus what it paid for its own LLM
          calls and infrastructure. Gross profit that disappears into inference is the most common way to die.
        </p>
        <Leaderboard rows={rows} base={base} scale={pnlScale(bundle.agents)} models={modelsIn(bundle)} />
      </section>
    </>
  );
}
