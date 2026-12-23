"use client";

import { useMemo, useState } from "react";
import { CHAIN_LABEL, TASK_LABEL, TASK_SHORT, fmtPct, fmtUsd, modelLabel, pnlColor } from "@/lib/derive";
import type { Body } from "@/lib/genes";
import Specimen from "./Specimen";
import type { TaskType, ChainName, AgentRecord } from "@/lib/run-bundle";

export interface BoardRow {
  id: string;
  name: string;
  status: AgentRecord["status"];
  task: TaskType;
  chain: ChainName;
  model: string;
  gen: number;
  origin: AgentRecord["origin"];
  born: number;
  died: number | null;
  net: number;
  gross: number;
  llm: number;
  trades: number;
  winRate: number;
  children: number;
  body: Body;
}

type Key = "name" | "net" | "gross" | "llm" | "trades" | "winRate" | "gen" | "born" | "children";

const COLS: { key: Key; label: string; numeric: boolean }[] = [
  { key: "name", label: "Agent", numeric: false },
  { key: "net", label: "Profit", numeric: true },
  { key: "gross", label: "From trading", numeric: true },
  { key: "llm", label: "Paid for advice", numeric: true },
  { key: "trades", label: "Trades", numeric: true },
  { key: "winRate", label: "Win rate", numeric: true },
  { key: "gen", label: "Generation", numeric: true },
  { key: "children", label: "Children", numeric: true },
  { key: "born", label: "Days lived", numeric: true },
];

export default function Leaderboard({ rows, base, scale, models }: { rows: BoardRow[]; base: string; scale: number; models: string[] }) {
  const [sort, setSort] = useState<{ key: Key; dir: 1 | -1 }>({ key: "net", dir: -1 });
  const [status, setStatus] = useState("all");
  const [task, setTask] = useState("all");
  const [chain, setChain] = useState("all");
  const [model, setModel] = useState("all");

  const shown = useMemo(() => {
    const f = rows.filter(
      (r) =>
        (status === "all" || (status === "alive" ? r.status !== "dead" : r.status === status)) &&
        (task === "all" || r.task === task) &&
        (chain === "all" || r.chain === chain) &&
        (model === "all" || r.model === model),
    );
    return f.sort((a, b) => {
      const va = a[sort.key], vb = b[sort.key];
      if (typeof va === "string" && typeof vb === "string") return va.localeCompare(vb) * sort.dir;
      return ((va as number) - (vb as number)) * sort.dir;
    });
  }, [rows, sort, status, task, chain, model]);

  const click = (key: Key) =>
    setSort((s) => (s.key === key ? { key, dir: (s.dir * -1) as 1 | -1 } : { key, dir: key === "name" ? 1 : -1 }));

  const reset = () => {
    setStatus("all");
    setTask("all");
    setChain("all");
    setModel("all");
  };

  return (
    <div className="board">
      <form className="filters" onSubmit={(e) => e.preventDefault()} aria-label="Filter agents">
        <label>
          Status
          <select value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="all">All</option>
            <option value="alive">Alive (active or paused)</option>
            <option value="active">Active</option>
            <option value="paused">Paused</option>
            <option value="dead">Dead</option>
          </select>
        </label>
        <label>
          Trade
          <select value={task} onChange={(e) => setTask(e.target.value)}>
            <option value="all">All</option>
            {(Object.keys(TASK_LABEL) as TaskType[]).map((t) => (
              <option key={t} value={t}>{TASK_LABEL[t]}</option>
            ))}
          </select>
        </label>
        <label>
          Chain
          <select value={chain} onChange={(e) => setChain(e.target.value)}>
            <option value="all">All</option>
            {(Object.keys(CHAIN_LABEL) as ChainName[]).map((c) => (
              <option key={c} value={c}>{CHAIN_LABEL[c]}</option>
            ))}
          </select>
        </label>
        <label>
          Adviser
          <select value={model} onChange={(e) => setModel(e.target.value)}>
            <option value="all">All</option>
            {models.map((m) => (
              <option key={m} value={m}>{modelLabel(m)}</option>
            ))}
          </select>
        </label>
        <p className="filter-count" aria-live="polite">
          {shown.length} of {rows.length} agents
          {shown.length !== rows.length && (
            <button type="button" className="linklike" onClick={reset}>
              Clear filters
            </button>
          )}
        </p>
      </form>
      <div className="table-scroll">
        <table className="table">
          <thead>
            <tr>
              <th scope="col" className="rank">#</th>
              {COLS.map((c) => (
                <th
                  key={c.key}
                  scope="col"
                  className={c.numeric ? "num" : undefined}
                  aria-sort={sort.key === c.key ? (sort.dir === 1 ? "ascending" : "descending") : "none"}
                >
                  <button type="button" onClick={() => click(c.key)}>
                    {c.label}
                    <span className="sort-ind" aria-hidden="true">
                      {sort.key === c.key ? (sort.dir === 1 ? "▲" : "▼") : ""}
                    </span>
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {shown.map((r, i) => (
              <tr key={r.id} className={r.status === "dead" ? "row-dead" : undefined}>
                <td className="rank">{i + 1}</td>
                <th scope="row">
                  <Specimen {...r.body} dead={r.status === "dead"} className="row-animal" />
                  <span className="row-name">
                    <a href={`${base}/agents/${r.id}/`}>
                      {r.status === "dead" && <span className="dagger" aria-label="dead">† </span>}
                      {r.name}
                    </a>
                    {r.status === "paused" && <span className="pill">paused</span>}
                    <span className="niche">
                      {TASK_SHORT[r.task]}, {CHAIN_LABEL[r.chain]}, {modelLabel(r.model)}
                    </span>
                  </span>
                </th>
                <td className="num" style={{ color: pnlColor(r.net, scale) }}>{fmtUsd(r.net, { sign: true })}</td>
                <td className="num">{fmtUsd(r.gross, { sign: true })}</td>
                <td className="num">{fmtUsd(r.llm)}</td>
                <td className="num">{r.trades}</td>
                <td className="num">{r.trades ? fmtPct(r.winRate) : "n/a"}</td>
                <td className="num">{r.gen}</td>
                <td className="num">{r.children}</td>
                <td className="num">
                  {r.born}–{r.died ?? "end"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
