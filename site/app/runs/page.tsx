import type { Metadata } from "next";
import Link from "next/link";
import { getRun, getRunIndex, getDefaultRunId } from "@/lib/data";
import { brainLabel, fmtDate, fmtUsd, headline, modeLabel } from "@/lib/derive";

export const metadata: Metadata = { title: "Recorded runs", description: "Complete evolutions, recorded from start to finish." };

export default function RunsPage() {
  const runs = getRunIndex();
  const def = getDefaultRunId();
  return (
    <section className="wrap section">
      <h1>Recorded runs</h1>
      <p className="section-lede">
        Each of these is one complete evolution, recorded from the first founder to the final test. The labels say how it was
        made: whether the market was simulated or live, and whether Claude or a rule-following stand-in advised the agents.
      </p>
      <ul className="run-list">
        {runs.map((r) => {
          const b = getRun(r.id);
          const h = headline(b);
          return (
            <li key={r.id}>
              <h2>
                <Link href={`/runs/${r.id}/`}>{r.title}</Link>
                {r.id === def && <span className="pill">shown on the front page</span>}
              </h2>
              <ul className="badges">
                <li className={`badge ${r.mode === "devnet" ? "badge-live" : "badge-sim"}`}>{modeLabel(r.mode)}</li>
                <li className={`badge ${r.brain === "claude" ? "badge-claude" : "badge-offline"}`}>{brainLabel(r.brain)}</li>
              </ul>
              <p>
                Recorded {fmtDate(r.created_at)}. {b.run.epoch_count} epochs, {h.lived} agents, {h.deaths} deaths, held-out
                mean {fmtUsd(h.evolved, { sign: true })} evolved against {fmtUsd(h.seeds, { sign: true })} for the seeds.
              </p>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
