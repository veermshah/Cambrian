"use client";

// Evolve a fresh swarm on the visitor's own machine. The simulator is the
// project's Go code compiled to WebAssembly; nothing is sent anywhere.

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Phylogeny from "@/components/Phylogeny";
import Changes from "@/components/Changes";
import Specimen from "@/components/Specimen";
import { HoldoutBars } from "@/components/HoldoutBars";
import { CHAIN_LABEL, fmtUsd, headline, pnlScale } from "@/lib/derive";
import { anatomy, bodyOf, mutationTints } from "@/lib/genes";
import { PLAIN, causeInWords } from "@/lib/plain";
import { treeData } from "@/lib/phylo";
import type { AgentRecord, RunBundle } from "@/lib/run-bundle";

const DAYS = 30;
const MAX_SEED = 999_999;

type State = { kind: "idle" } | { kind: "running"; seed: number; day: number | null } | { kind: "done"; seed: number; bundle: RunBundle } | { kind: "failed"; why: string };

function AgentDetail({ a, bundle, onPick }: { a: AgentRecord; bundle: RunBundle; onPick: (id: string) => void }) {
  const byId = new Map(bundle.agents.map((x) => [x.id, x]));
  const parent = a.parent_id ? byId.get(a.parent_id) : undefined;
  const other = a.second_parent_id ? byId.get(a.second_parent_id) : undefined;
  const lesson = bundle.lessons.find((l) => l.agent_id === a.id);
  const link = (x: AgentRecord) => <button type="button" className="linklike inline" onClick={() => onPick(x.id)}>{x.name}</button>;
  return (
    <article className="detail">
      <Specimen {...bodyOf(a)} dead={a.status === "dead"} pose={parent ? mutationTints(parent, a) : undefined} className="detail-animal" label={`${a.name}, drawn from its settings`} />
      <div>
        <h3>{a.status === "dead" && "† "}{a.name}</h3>
        <p>
          {PLAIN[a.task_type].title} on {CHAIN_LABEL[a.chain]}.{" "}
          {parent ? <>Born on day {a.birth_epoch} to {link(parent)}{other && <> and {link(other)}</>}. </> : "A founder. "}
          {a.death_epoch ? `Died on day ${a.death_epoch}: ${causeInWords(a.cause_of_death ?? "")}. ` : "Alive at the end. "}
          {a.children.length > 0 && <>{a.children.length} {a.children.length === 1 ? "child" : "children"}. </>}
        </p>
        <p>
          Made <strong className={a.net_pnl_usd < 0 ? "neg" : "pos"}>{fmtUsd(a.net_pnl_usd, { sign: true })}</strong> from {a.trade_count} trades, after costs.
        </p>
        <dl className="traits">
          {anatomy(a).map((t) => <div key={t.part}><dt>{t.part}</dt><dd>{t.means}</dd></div>)}
        </dl>
        {parent && a.genome_diff.length > 0 && (
          <>
            <p className="diff-title">What is different from its parent</p>
            <Changes diff={a.genome_diff} />
          </>
        )}
        {lesson && <p className="lesson">{lesson.text}</p>}
      </div>
    </article>
  );
}

export default function GrowView() {
  const [text, setText] = useState("");
  const [state, setState] = useState<State>({ kind: "idle" });
  const [picked, setPicked] = useState<string | null>(null);
  const worker = useRef<Worker | null>(null);
  const detail = useRef<HTMLDivElement>(null);

  const grow = useCallback((seed: number) => {
    worker.current?.terminate();
    const w = new Worker("/wasm/worker.js");
    worker.current = w;
    setPicked(null);
    setState({ kind: "running", seed, day: null });
    window.history.replaceState(null, "", `?seed=${seed}`);
    w.onmessage = ({ data }) => {
      if (data.bundle) {
        setState({ kind: "done", seed, bundle: data.bundle as RunBundle });
        w.terminate();
      } else if (data.error) setState({ kind: "failed", why: String(data.error) });
      else setState({ kind: "running", seed, day: data.epoch as number });
    };
    w.onerror = () => setState({ kind: "failed", why: "your browser could not start the simulator" });
    w.postMessage({ seed });
  }, []);

  useEffect(() => {
    const asked = Number(new URLSearchParams(window.location.search).get("seed"));
    setText(String(Number.isInteger(asked) && asked > 0 && asked <= MAX_SEED ? asked : 1 + Math.floor(Math.random() * 9999)));
    return () => worker.current?.terminate();
  }, []);

  const seed = Number(text);
  const valid = Number.isInteger(seed) && seed > 0 && seed <= MAX_SEED;
  const bundle = state.kind === "done" ? state.bundle : null;
  const tree = useMemo(() => (bundle ? treeData(bundle) : null), [bundle]);
  const h = bundle && headline(bundle);
  const agent = bundle?.agents.find((a) => a.id === picked) ?? null;
  const pick = (id: string) => {
    setPicked(id);
    setTimeout(() => detail.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }), 30);
  };
  const running = state.kind === "running";

  return (
    <div className="wrap section grow">
      <h1>Grow your own swarm</h1>
      <p className="lede">
        Pick a number. It decides the weather in a make-believe market and every roll of the dice after that. Eight
        founders will live through {DAYS} days of it, on your own computer, in a few seconds.
      </p>
      <form
        className="grow-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (valid) grow(seed);
        }}
      >
        <label htmlFor="seed">Number</label>
        <input id="seed" inputMode="numeric" value={text} onChange={(e) => setText(e.target.value.replace(/\D/g, "").slice(0, 6))} aria-invalid={text !== "" && !valid} />
        <button type="submit" className="btn btn-primary" disabled={!valid || running}>{state.kind === "done" ? "Grow again" : "Grow a swarm"}</button>
        <button
          type="button"
          className="btn btn-quiet"
          disabled={running}
          onClick={() => {
            const s = 1 + Math.floor(Math.random() * 9999);
            setText(String(s));
            grow(s);
          }}
        >
          Surprise me
        </button>
      </form>
      <p className="dim fine">
        The same number always gives the same swarm. The simulator is a 3.5 MB download the first time, and nothing you do here
        is sent anywhere. No AI model is called: the agents&apos; adviser is a stand-in that follows fixed rules.
      </p>

      {running && (
        <div className="grow-progress" role="status">
          <p>{state.day === null ? "Fetching the simulator" : state.day >= DAYS ? "Testing the survivors on ten days nobody has seen" : `Day ${state.day} of ${DAYS}`}</p>
          <progress max={DAYS} value={state.day ?? 0} />
        </div>
      )}
      {state.kind === "failed" && <p className="notice" role="alert">The swarm did not grow: {state.why}. Try again, or use a recent version of your browser.</p>}

      {bundle && tree && h && (
        <div className="grown" key={bundle.run.id}>
          <h2>Swarm {state.kind === "done" && state.seed}</h2>
          <p className="section-lede">
            {h.lived - bundle.agents.filter((a) => a.origin === "seed").length} children were born and {h.deaths} agents died.{" "}
            {h.rejected} of {h.proposals} proposed children failed a check. On ten unseen days the evolved agents averaged{" "}
            {fmtUsd(h.evolved, { sign: true })} each and the founders {fmtUsd(h.seeds, { sign: true })}, so this time{" "}
            <strong>{h.evolved > h.seeds ? "evolution helped" : "evolution did not help"}</strong>.
          </p>
          <Phylogeny data={tree} base="" scale={pnlScale(bundle.agents)} variant="full" autoplay unit="Day" onPick={pick} />
          <div ref={detail} aria-live="polite">{agent && <AgentDetail a={agent} bundle={bundle} onPick={pick} />}</div>
          <h2>Ten unseen days</h2>
          <HoldoutBars bundle={bundle} />
          <h2>Everyone who lived</h2>
          <ul className="cards">
            {bundle.agents.map((a) => (
              <li key={a.id} className={`card${a.status === "dead" ? " is-dead" : ""}`}>
                <button type="button" onClick={() => pick(a.id)}>
                  <Specimen {...bodyOf(a)} dead={a.status === "dead"} className="card-animal" />
                  <h3>{a.status === "dead" && "† "}{a.name}</h3>
                </button>
                <p className={a.net_pnl_usd < 0 ? "neg" : "pos"}>{fmtUsd(a.net_pnl_usd, { sign: true })}</p>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
