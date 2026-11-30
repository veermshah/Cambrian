#!/usr/bin/env node
// Deterministic sample run bundle for layout work.
//
// This is NOT a real Cambrian run. It fakes a market, fakes agent P&L and
// writes stand-in strategist text so the site has something realistic to
// render before `go run ./cmd/sim` produces real bundles. The output is
// labelled as generated sample data in run.title, run.notes and run.brain.
//
// Usage: node scripts/make-sample.mjs   (writes public/runs/sample.json and
// adds or refreshes its entry in public/runs/index.json)

import { readFileSync, writeFileSync, existsSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const outDir = join(here, "..", "public", "runs");

// ---------------------------------------------------------------- random

function mulberry32(a) {
  return function () {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const SEED = Number(process.env.SAMPLE_SEED ?? 47);
const rand = mulberry32(SEED);
const r = (lo, hi) => lo + (hi - lo) * rand();
const ri = (lo, hi) => Math.floor(r(lo, hi + 1));
const pick = (arr) => arr[Math.floor(rand() * arr.length)];
const chance = (p) => rand() < p;
function gauss() {
  let u = 0, v = 0;
  while (u === 0) u = rand();
  while (v === 0) v = rand();
  return Math.sqrt(-2 * Math.log(u)) * Math.cos(2 * Math.PI * v);
}
const round = (x, d = 2) => Math.round(x * 10 ** d) / 10 ** d;
const clamp = (x, lo, hi) => Math.max(lo, Math.min(hi, x));

// ---------------------------------------------------------------- run frame

const EPOCHS = 30;
const HOLDOUT_EPOCHS = 7;
const EPOCH_HOURS = 24;
const POINTS_PER_EPOCH = 8;
const START = Date.UTC(2026, 8, 1, 0, 0, 0); // 2026-09-01
const CAPITAL = 1000;
const MAX_ALIVE = 20;

const iso = (ms) => new Date(ms).toISOString().replace(/\.\d{3}Z$/, "Z");
const epochStart = (e) => START + (e - 1) * EPOCH_HOURS * 3600e3;
const epochEnd = (e) => epochStart(e + 1);

// Regimes by epoch (inclusive ranges). The holdout window is a bear
// market the evolution never saw.
const REGIME_PLAN = [
  [1, 6, "bull"],
  [7, 10, "chop"],
  [11, 13, "crash"],
  [14, 18, "recovery"],
  [19, 24, "bull"],
  [25, 30, "chop"],
  [31, 37, "bear"],
];
const regimeOf = (e) => REGIME_PLAN.find(([a, b]) => e >= a && e <= b)[2];

const DRIFT = { bull: 0.012, chop: 0.0, crash: -0.06, recovery: 0.016, bear: -0.011 };
const VOL = { bull: 0.028, chop: 0.022, crash: 0.06, recovery: 0.035, bear: 0.03 };

// ---------------------------------------------------------------- market

const points = [];
let sol = 142.5, eth = 2480;
for (let e = 1; e <= EPOCHS + HOLDOUT_EPOCHS; e++) {
  const reg = regimeOf(e);
  for (let k = 0; k < POINTS_PER_EPOCH; k++) {
    const t = epochStart(e) + (k * EPOCH_HOURS * 3600e3) / POINTS_PER_EPOCH;
    const shock = gauss();
    const dSol = DRIFT[reg] / POINTS_PER_EPOCH + (VOL[reg] / Math.sqrt(POINTS_PER_EPOCH)) * shock;
    const dEth = 0.7 * dSol + 0.3 * (VOL[reg] / Math.sqrt(POINTS_PER_EPOCH)) * gauss() * 0.8;
    sol *= 1 + dSol;
    eth *= 1 + dEth;
    points.push({ t: iso(t), sol: round(sol), eth: round(eth), epoch: e });
  }
}
const epochReturn = new Map();
for (let e = 1; e <= EPOCHS + HOLDOUT_EPOCHS; e++) {
  const pts = points.filter((p) => p.epoch === e);
  const prev = points.filter((p) => p.epoch === e - 1).at(-1) ?? pts[0];
  epochReturn.set(e, pts.at(-1).sol / prev.sol - 1);
}
const regimes = [];
for (const [a, b, label] of REGIME_PLAN) {
  regimes.push({ start: iso(epochStart(a)), end: iso(epochEnd(b)), label });
}

// ---------------------------------------------------------------- genomes

const TASKS = ["cross_chain_yield", "liquidity_provision", "liquidation_hunting", "momentum"];
const CHAINS = ["solana", "base"];
const MODELS = ["claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5"];
const MODEL_SHORT = { "claude-haiku-5-5": "Haiku", "claude-sonnet-5-5": "Sonnet", "claude-opus-5-5": "Opus" };

// Per-epoch LLM spend by model (strategist calls at its interval).
const MODEL_COST = { "claude-haiku-5-5": 0.05, "claude-sonnet-5-5": 0.32, "claude-opus-5-5": 1.35 };
// Extra edge a stronger strategist adds, as a fraction of capital per epoch.
const MODEL_EDGE = { "claude-haiku-5-5": 0.0, "claude-sonnet-5-5": 0.0009, "claude-opus-5-5": 0.0016 };
const MODEL_INTERVAL = { "claude-haiku-5-5": 900, "claude-sonnet-5-5": 1800, "claude-opus-5-5": 3600 };

// Base edge per task per regime, fraction of capital per epoch.
const TASK_EDGE = {
  cross_chain_yield: { bull: 0.0016, chop: 0.0015, crash: -0.0012, recovery: 0.0014, bear: 0.0011 },
  liquidity_provision: { bull: -0.0012, chop: 0.0042, crash: -0.0065, recovery: -0.0008, bear: 0.0004 },
  liquidation_hunting: { bull: -0.0006, chop: 0.0, crash: 0.022, recovery: 0.0016, bear: 0.0055 },
  momentum: { bull: 0.0085, chop: -0.0045, crash: -0.014, recovery: 0.007, bear: -0.0028 },
};
const TASK_NOISE = { cross_chain_yield: 0.0015, liquidity_provision: 0.004, liquidation_hunting: 0.006, momentum: 0.008 };
const TASK_TRADES = { cross_chain_yield: [1, 3], liquidity_provision: [3, 6], liquidation_hunting: [0, 5], momentum: [5, 12] };

// Config knobs, their ranges, and the hidden optimum the market rewards.
// Distance from optimum costs edge, so mutation can genuinely help.
const KNOBS = {
  cross_chain_yield: {
    min_apy_spread_bps: { lo: 20, hi: 200, opt: 85, step: 15, int: true },
    max_bridge_fee_bps: { lo: 2, hi: 40, opt: 12, step: 4, int: true },
    rebalance_hours: { lo: 2, hi: 48, opt: 12, step: 4, int: true },
  },
  liquidity_provision: {
    range_width_pct: { lo: 1, hi: 20, opt: 7, step: 1.5 },
    rebalance_drift_pct: { lo: 0.5, hi: 10, opt: 3, step: 0.8 },
    fee_tier_bps: { lo: 1, hi: 100, opt: 30, step: 10, int: true },
  },
  liquidation_hunting: {
    min_health_factor: { lo: 1.0, hi: 1.2, opt: 1.04, step: 0.02, d: 3 },
    max_gas_gwei: { lo: 0.01, hi: 2, opt: 0.4, step: 0.2 },
    min_bonus_bps: { lo: 50, hi: 1000, opt: 300, step: 80, int: true },
  },
  momentum: {
    lookback_hours: { lo: 2, hi: 72, opt: 18, step: 6, int: true },
    entry_threshold: { lo: 0.1, hi: 1.5, opt: 0.55, step: 0.12 },
    trailing_stop_pct: { lo: 0.5, hi: 8, opt: 2.2, step: 0.6 },
    max_position_pct: { lo: 5, hi: 60, opt: 25, step: 6, int: true },
  },
};
const fmtKnob = (spec, v) => (spec.int ? Math.round(v) : round(v, spec.d ?? 2));

function configFor(task, closeness) {
  const cfg = {};
  for (const [k, spec] of Object.entries(KNOBS[task])) {
    const span = spec.hi - spec.lo;
    const off = (1 - closeness) * span * 0.45 * (chance(0.5) ? 1 : -1) * r(0.6, 1.2);
    cfg[k] = fmtKnob(spec, clamp(spec.opt + off, spec.lo, spec.hi));
  }
  cfg.position_size_usd = 250;
  return cfg;
}
function configFit(task, cfg) {
  // 1 at the optimum, falling towards 0 at the edge of the range.
  let s = 0, n = 0;
  for (const [k, spec] of Object.entries(KNOBS[task])) {
    const d = Math.abs(cfg[k] - spec.opt) / (spec.hi - spec.lo);
    s += 1 - Math.min(1, d * 2.2);
    n++;
  }
  return s / n;
}

const PROMPTS = {
  cross_chain_yield:
    "You manage a stablecoin yield position across lending markets. Each check-in you see current supply APYs, bridge fees and your position. Move funds only when the spread clears your threshold after fees. Never chase a rate that appeared in the last hour.",
  liquidity_provision:
    "You run a concentrated liquidity position. Each check-in you see the pool price, your range, fees earned and impermanent loss so far. Re-center only when drift costs more than the rebalance. Prefer wider ranges when volatility rises.",
  liquidation_hunting:
    "You watch lending markets for positions near liquidation. Each check-in you see the health-factor distribution, gas and recent liquidation bonuses. Tune how close to the line you watch and how much gas you will pay. Do not compete for liquidations you cannot win.",
  momentum:
    "You trade short-term momentum on the chain's main pair. Each check-in you see returns over several windows, realized volatility and your recent trades. Adjust lookback, entry threshold and stops. Sitting out is a valid decision.",
};
const PROMPT_ADDENDA = [
  "Weigh your own LLM cost against the expected gain of any change.",
  "If two consecutive changes lost money, revert the most recent one.",
  "State the single number that would make you reverse this decision.",
  "Prefer one small change over several large ones.",
  "Treat a regime change as a reason to re-read your learned rules first.",
];
const BANDITS = {
  cross_chain_yield: ["thompson:venue_select", "epsilon:bridge_route"],
  liquidity_provision: ["thompson:range_width", "ucb:fee_tier"],
  liquidation_hunting: ["thompson:market_select", "ucb:gas_bid"],
  momentum: ["thompson:entry_window", "ucb:stop_style"],
};
const RULE_BANK = {
  cross_chain_yield: [
    "Skip moves where the bridge fee eats more than a third of a week's spread.",
    "APY spikes on new markets mean-revert within a day; wait one check-in.",
    "Keep 10% idle on the home chain to avoid forced bridging.",
  ],
  liquidity_provision: [
    "Widen the range before known high-volatility hours, not after.",
    "A rebalance that costs more than two days of fees is not worth it.",
    "When price trends for six hours straight, step out of the pool.",
  ],
  liquidation_hunting: [
    "Bid gas only up to a third of the expected bonus.",
    "Watch the 1.02 to 1.06 health band; below that the bots already won.",
    "Sharp drops of more than 4% in an hour are when liquidations cluster.",
  ],
  momentum: [
    "Halve size when realized volatility doubles its weekly average.",
    "Two stop-outs in a row means the trend is over; stand aside for a day.",
    "Ignore signals in the first hour after a 5% candle.",
  ],
};

// Burgess Shale and Chengjiang fauna for seed names; species epithets for descendants.
const GENERA = ["Anomalocaris", "Opabinia", "Hallucigenia", "Marrella", "Wiwaxia", "Pikaia", "Ottoia", "Haikouichthys"];
const EPITHETS = [
  "ferox", "regalis", "sparsa", "splendens", "corrugata", "gracilens", "prolifica", "canadensis", "minor",
  "lenta", "audax", "vorax", "tenuis", "robusta", "lucida", "fortis", "rapida", "obscura", "pertinax",
  "nimbus", "callida", "astuta", "serena", "vigilans", "prudens", "insolita", "velox", "parca", "furtiva",
  "tardigrada", "aurea", "nocturna", "media", "nova", "ultima", "vetus", "amplia", "brevis", "longa",
];
let epithetIdx = 0;

// ---------------------------------------------------------------- state

const agents = [];
const byId = new Map();
const events = [];
const decisions = [];
const proposals = [];
const lessons = [];
const epochsOut = [];
const archive = [];
let nextAgent = 1;
let nextProposal = 1;
let orchestratorCalls = 0;
let orchestratorSpend = 0;

function newId() {
  return `ag-${String(nextAgent++).padStart(3, "0")}`;
}
function rootOf(a) {
  let cur = a;
  while (cur.parent_id) cur = byId.get(cur.parent_id);
  return cur.id;
}
function ancestors(a, depth = 3) {
  const out = [];
  let cur = a;
  for (let i = 0; i < depth && cur.parent_id; i++) {
    cur = byId.get(cur.parent_id);
    out.push(cur);
  }
  return out;
}
function event(epoch, type, agent_id, text, offsetH = 23.5) {
  events.push({ epoch, at: iso(epochStart(epoch) + offsetH * 3600e3), type, agent_id, text });
}

function makeAgent({ task, chain, model, config, prompt, rules, parent, second, origin, epoch, name, diff, summary }) {
  const id = newId();
  const a = {
    id,
    name,
    parent_id: parent ? parent.id : null,
    second_parent_id: second ? second.id : null,
    origin,
    generation: parent ? Math.max(parent.generation, second ? second.generation : 0) + 1 : 0,
    birth_epoch: epoch,
    death_epoch: null,
    status: "active",
    cause_of_death: null,
    task_type: task,
    chain,
    model,
    niche: `${task}|${chain}|${model}`,
    genome: {
      strategist_prompt: prompt,
      strategy_config: config,
      bandit_policies: BANDITS[task],
      learned_rules: rules,
      strategist_interval_seconds: MODEL_INTERVAL[model],
    },
    genome_diff: diff ?? [],
    mutation_summary: summary ?? null,
    capital_usd: CAPITAL,
    gross_pnl_usd: 0,
    llm_cost_usd: 0,
    infra_cost_usd: 0,
    net_pnl_usd: 0,
    trade_count: 0,
    win_rate: 0,
    equity: [],
    children: [],
    clade_wins: 0,
    clade_losses: 0,
    obituary: null,
    // private sim state, stripped before writing
    _wins: 0,
    _losingStreak: 0,
    _pausedUntil: 0,
    _pauseCount: 0,
    _lastEpochNet: 0,
  };
  agents.push(a);
  byId.set(id, a);
  if (parent) parent.children.push(id);
  if (second) second.children.push(id);
  return a;
}

// ---------------------------------------------------------------- seeds

const SEED_PLAN = [
  ["momentum", "solana", "claude-sonnet-5-5"],
  ["liquidity_provision", "solana", "claude-haiku-5-5"],
  ["liquidation_hunting", "base", "claude-opus-5-5"],
  ["cross_chain_yield", "base", "claude-haiku-5-5"],
  ["momentum", "base", "claude-opus-5-5"],
  ["cross_chain_yield", "solana", "claude-sonnet-5-5"],
  ["liquidity_provision", "base", "claude-sonnet-5-5"],
  ["liquidation_hunting", "solana", "claude-haiku-5-5"],
];
SEED_PLAN.forEach(([task, chain, model], i) => {
  makeAgent({
    task, chain, model,
    config: configFor(task, r(0.25, 0.6)),
    prompt: PROMPTS[task],
    rules: [{ id: `r-${task.slice(0, 3)}-1`, text: RULE_BANK[task][0], confidence: 0.5 }],
    parent: null, second: null, origin: "seed", epoch: 1,
    name: GENERA[i],
  });
});
for (const a of agents) event(1, "birth", a.id, `${a.name} seeded: ${a.task_type.replace(/_/g, " ")} on ${a.chain}, ${MODEL_SHORT[a.model]} strategist.`, 0);
event(1, "milestone", null, "Run started with 8 hand-written seed genomes, $1,000 each.", 0);
const seedGenomes = agents.map((a) => structuredClone({ id: a.id, task: a.task_type, chain: a.chain, model: a.model, config: a.genome.strategy_config }));

// ---------------------------------------------------------------- text

const pct = (x, d = 1) => `${(x * 100).toFixed(d)}%`;
const usd = (x) => `${x < 0 ? "-" : ""}$${Math.abs(x).toFixed(2)}`;

function strategistText(a, epoch, reg) {
  const ret = epochReturn.get(epoch);
  const asset = a.chain === "solana" ? "SOL" : "ETH";
  const cfg = a.genome.strategy_config;
  const knobs = KNOBS[a.task_type];
  const knob = pick(Object.keys(knobs));
  const spec = knobs[knob];
  const towards = cfg[knob] < spec.opt ? 1 : -1;
  // Strategists are right more often than not, and stronger models more so.
  const accuracy = { "claude-haiku-5-5": 0.55, "claude-sonnet-5-5": 0.68, "claude-opus-5-5": 0.78 }[a.model];
  const dir = chance(accuracy) ? towards : -towards;
  const doChange = chance(0.65);
  const before = cfg[knob];
  const after = fmtKnob(spec, clamp(before + dir * spec.step * r(0.5, 1), spec.lo, spec.hi));
  const changes = doChange && after !== before ? { [knob]: after } : {};
  const pretty = knob.replace(/_/g, " ");
  const last = a._lastEpochNet;
  const lead = {
    cross_chain_yield: `Best supply spread between my two venues is ${ri(40, 160)} bps against a bridge cost of ${ri(4, 22)} bps.`,
    liquidity_provision: `Pool price drifted ${r(0.4, 6).toFixed(1)}% from my range center; fees covered ${ri(30, 140)}% of impermanent loss over the last epoch.`,
    liquidation_hunting: `${ri(3, 41)} positions on ${a.chain === "solana" ? "Kamino and marginfi" : "Aave and Morpho"} sit between health 1.00 and 1.10; I won ${ri(0, 4)} of ${ri(4, 9)} attempts last epoch.`,
    momentum: `${asset} moved ${pct(ret)} over the epoch with realized volatility near ${pct(VOL[reg] * r(0.8, 1.3))}.`,
  }[a.task_type];
  const read = {
    bull: "The trend is intact and pullbacks are being bought.",
    chop: "Price is ranging with no follow-through in either direction.",
    crash: "This is a liquidation cascade, not a dip.",
    recovery: "Volatility is fading and the rebound is holding.",
  }[reg];
  const pnlLine = `My last epoch closed at ${usd(last)} net after ${usd(MODEL_COST[a.model])} of my own inference.`;
  let decision, signal;
  if (Object.keys(changes).length) {
    decision = `Moving ${pretty} from ${before} to ${after}. ${pick([
      "One change at a time so the next epoch tells me whether it worked.",
      "If the next epoch is worse I will revert it.",
      "This should cut churn without giving up much upside.",
      "Small enough that a wrong call costs little.",
    ])}`;
    signal = dir > 0 ? pick(["widen", "scale_up", "loosen"]) : pick(["tighten", "scale_down", "defend"]);
  } else {
    decision = pick([
      "No change. The current settings fit this market and another call would cost more than it saves.",
      "Holding. Nothing in this window clears the bar for a config change.",
      "Standing pat; I will re-check after the next settlement.",
    ]);
    signal = "hold";
  }
  if (reg === "crash" && a.task_type === "momentum") signal = "pause_entries";
  return { reasoning: `${lead} ${read} ${pnlLine} ${decision}`, signal, changes };
}

const CAUSES = [
  ["drawdown", "Breached the loss limit"],
  ["costs", "Inference costs outran gross profit"],
  ["streak", "Lost money for too many epochs in a row"],
];

function obituaryFor(a, cause, reg) {
  const t = a.task_type.replace(/_/g, " ");
  const lines = {
    drawdown: `${a.name} ran ${t} on ${a.chain} into a ${reg} market and kept its exposure as conditions turned. It closed ${usd(a.net_pnl_usd)} net after ${a.trade_count} trades.`,
    costs: `${a.name} made ${usd(a.gross_pnl_usd)} gross but paid ${usd(a.llm_cost_usd)} for ${MODEL_SHORT[a.model]} strategist calls, so every epoch it thought harder than it earned.`,
    streak: `${a.name} lost money in ${a._losingStreak} straight epochs. Its strategist kept adjusting ${Object.keys(a.genome.strategy_config)[0].replace(/_/g, " ")} but never found a setting that worked in ${reg}.`,
  };
  return lines[cause];
}
function lessonFor(a, cause, reg) {
  const t = a.task_type;
  if (cause === "costs")
    return { category: "cost", text: `${MODEL_SHORT[a.model]} is too expensive for ${t.replace(/_/g, " ")} at $${CAPITAL} capital; the edge it adds is smaller than its bill. Prefer a cheaper strategist unless capital grows.` };
  if (t === "momentum" && (reg === "chop" || reg === "crash"))
    return { category: "regime", text: `Momentum entries in a ${reg} market get stopped out repeatedly. Cut size or stand aside when ${reg === "chop" ? "multi-window returns disagree" : "hourly drops exceed 4%"}.` };
  if (t === "liquidity_provision")
    return { category: "regime", text: "Narrow LP ranges bleed in trending markets. Widen the range or exit when price trends for more than a few hours." };
  if (t === "liquidation_hunting")
    return { category: "execution", text: "Gas bids above a third of the expected bonus lose money even on won liquidations. Cap the bid." };
  return { category: "risk", text: `Losses compounded because nothing reduced size after the first bad epoch. Halve position size after a losing epoch in ${reg}.` };
}

// ---------------------------------------------------------------- reproduction

function betaSample(a, b) {
  // Gamma via Marsaglia-Tsang for small integer-ish params is overkill; use
  // the order-statistic approximation good enough for a sample.
  const ga = gammaSample(a), gb = gammaSample(b);
  return ga / (ga + gb);
}
function gammaSample(k) {
  if (k < 1) return gammaSample(k + 1) * Math.pow(rand(), 1 / k);
  const d = k - 1 / 3, c = 1 / Math.sqrt(9 * d);
  for (;;) {
    let x, v;
    do { x = gauss(); v = 1 + c * x; } while (v <= 0);
    v = v * v * v;
    const u = rand();
    if (u < 1 - 0.0331 * x ** 4) return d * v;
    if (Math.log(u) < 0.5 * x * x + d * (1 - v + Math.log(v))) return d * v;
  }
}

function mutate(parent, epoch) {
  const cfg = structuredClone(parent.genome.strategy_config);
  const diff = [];
  const changes = [];
  let task = parent.task_type, chain = parent.chain, model = parent.model;
  let prompt = parent.genome.strategist_prompt;
  let rules = structuredClone(parent.genome.learned_rules);
  const roll = rand();
  if (roll < 0.05) {
    const nt = pick(TASKS.filter((t) => t !== task));
    diff.push({ path: "task_type", from: task, to: nt });
    changes.push(`switched task from ${task.replace(/_/g, " ")} to ${nt.replace(/_/g, " ")}`);
    task = nt;
    const fresh = configFor(nt, r(0.3, 0.6));
    for (const k of Object.keys(fresh)) diff.push({ path: `strategy_config.${k}`, from: cfg[k] ?? null, to: fresh[k] });
    Object.keys(cfg).forEach((k) => delete cfg[k]);
    Object.assign(cfg, fresh);
    prompt = PROMPTS[nt];
    rules = [{ id: `r-${nt.slice(0, 3)}-1`, text: RULE_BANK[nt][0], confidence: 0.5 }];
  } else {
    if (roll < 0.12) {
      const nc = chain === "solana" ? "base" : "solana";
      diff.push({ path: "chain", from: chain, to: nc });
      changes.push(`moved from ${chain} to ${nc}`);
      chain = nc;
    } else if (roll < 0.24) {
      const nm = pick(MODELS.filter((m) => m !== model));
      diff.push({ path: "model", from: model, to: nm });
      changes.push(`swapped its strategist from ${MODEL_SHORT[model]} to ${MODEL_SHORT[nm]}`);
      model = nm;
    }
    const knobs = Object.keys(KNOBS[task]);
    const n = ri(1, 2);
    for (let i = 0; i < n; i++) {
      const k = pick(knobs);
      const spec = KNOBS[task][k];
      const before = cfg[k];
      // Mutations are random, but the gates downstream filter bad ones.
      const after = fmtKnob(spec, clamp(before + gauss() * spec.step * 1.3, spec.lo, spec.hi));
      if (after === before || diff.some((d) => d.path === `strategy_config.${k}`)) continue;
      cfg[k] = after;
      diff.push({ path: `strategy_config.${k}`, from: before, to: after });
      changes.push(`${after > before ? "raised" : "lowered"} ${k.replace(/_/g, " ")} from ${before} to ${after}`);
    }
    if (chance(0.18)) {
      const add = pick(PROMPT_ADDENDA);
      if (!prompt.includes(add)) {
        diff.push({ path: "strategist_prompt", from: "(parent prompt)", to: `(parent prompt) + "${add}"` });
        changes.push("added a line to its strategist prompt");
        prompt = `${prompt} ${add}`;
      }
    }
  }
  if (!diff.length) {
    const k = Object.keys(KNOBS[task])[0];
    const spec = KNOBS[task][k];
    const before = cfg[k];
    cfg[k] = fmtKnob(spec, clamp(before + spec.step, spec.lo, spec.hi));
    diff.push({ path: `strategy_config.${k}`, from: before, to: cfg[k] });
    changes.push(`raised ${k.replace(/_/g, " ")} from ${before} to ${cfg[k]}`);
  }
  // Inherit the parent's learned rules, plus maybe one new one.
  const bank = RULE_BANK[task];
  const missing = bank.filter((t) => !rules.some((x) => x.text === t));
  if (missing.length && chance(0.4)) {
    const txt = pick(missing);
    rules.push({ id: `r-${task.slice(0, 3)}-${bank.indexOf(txt) + 1}`, text: txt, confidence: round(r(0.45, 0.7)) });
    diff.push({ path: "learned_rules", from: rules.length - 1, to: rules.length });
  }
  rules = rules.map((x) => ({ ...x, confidence: round(clamp(x.confidence + r(-0.05, 0.12), 0.1, 0.98)) }));
  const summary = changes.length ? `Mutation ${changes.join("; ")}.`.replace(/^Mutation (\w)/, (m, c) => `${c.toUpperCase()}`) : "Small numeric perturbation.";
  return { task, chain, model, config: cfg, prompt, rules, diff, summary };
}

function crossover(a, b) {
  // Module-level crossover: strategy module from a, strategist module from b.
  const diff = [];
  const task = a.task_type, chain = a.chain;
  const model = b.model;
  if (model !== a.model) diff.push({ path: "model", from: a.model, to: model });
  let prompt = a.genome.strategist_prompt;
  if (b.task_type === a.task_type && b.genome.strategist_prompt !== prompt) {
    prompt = b.genome.strategist_prompt;
    diff.push({ path: "strategist_prompt", from: "(parent A prompt)", to: "(parent B prompt)" });
  }
  const cfg = structuredClone(a.genome.strategy_config);
  if (b.task_type === a.task_type) {
    for (const k of Object.keys(KNOBS[task])) {
      if (chance(0.5) && b.genome.strategy_config[k] !== cfg[k]) {
        diff.push({ path: `strategy_config.${k}`, from: cfg[k], to: b.genome.strategy_config[k] });
        cfg[k] = b.genome.strategy_config[k];
      }
    }
  }
  const rules = [...a.genome.learned_rules];
  for (const x of b.genome.learned_rules) if (!rules.some((y) => y.text === x.text) && rules.length < 5) rules.push(x);
  if (rules.length > a.genome.learned_rules.length) diff.push({ path: "learned_rules", from: a.genome.learned_rules.length, to: rules.length });
  const summary = `Crossover: ${a.name}'s ${task.replace(/_/g, " ")} module on ${chain} with ${b.name}'s ${MODEL_SHORT[model]} strategist${diff.some((d) => d.path.startsWith("strategy_config")) ? " and some of its config" : ""}; pooled learned rules.`;
  return { task, chain, model, config: cfg, prompt, rules, diff, summary };
}

function childName(parent) {
  const genus = byId.get(rootOf(parent)).name;
  const ep = EPITHETS[epithetIdx++ % EPITHETS.length];
  return `${genus} ${ep}`;
}

function expectedEdge(task, chain, model, cfg, reg) {
  const fit = configFit(task, cfg);
  const chainAdj = chain === "base" ? 0.0003 : 0;
  return TASK_EDGE[task][reg] * (0.4 + 0.9 * fit) + (fit - 0.5) * 0.002 + MODEL_EDGE[model] + chainAdj;
}

// ---------------------------------------------------------------- main loop

const firstFlags = { death: false, crossover: false, pause: false };
let peakAlive = 8;

for (let e = 1; e <= EPOCHS; e++) {
  const reg = regimeOf(e);
  if (e > 1 && regimeOf(e - 1) !== reg) event(e, "milestone", null, `Market regime shifted from ${regimeOf(e - 1)} to ${reg}.`, 0.5);

  const born = [], died = [], paused = [];
  let epochNet = 0, epochLlm = 0;
  const orchBefore = orchestratorSpend;

  // --- trading and strategist calls
  for (const a of agents.filter((x) => x.status !== "dead" && x.birth_epoch <= e)) {
    if (a.birth_epoch === e && a.origin !== "seed") continue; // newborns start next epoch
    if (a.status === "paused") {
      if (a._pausedUntil < e) {
        a.status = "active";
        event(e, "resume", a.id, `${a.name} resumed trading after a one-epoch pause.`, 0.25);
      } else {
        a.infra_cost_usd += 0.04;
        a.net_pnl_usd -= 0.04;
        epochNet -= 0.04;
        a.equity.push({ epoch: e, equity_usd: round(CAPITAL + a.net_pnl_usd) });
        continue;
      }
    }
    const edge = expectedEdge(a.task_type, a.chain, a.model, a.genome.strategy_config, reg);
    const gross = CAPITAL * (edge + 1.7 * TASK_NOISE[a.task_type] * gauss());
    const llm = MODEL_COST[a.model] * r(0.85, 1.2);
    const infra = 0.06;
    const [tlo, thi] = TASK_TRADES[a.task_type];
    let trades = ri(tlo, thi);
    if (a.task_type === "liquidation_hunting" && reg === "crash") trades += ri(3, 8);
    const pWin = clamp(0.5 + gross / (CAPITAL * 0.02), 0.15, 0.85);
    let wins = 0;
    for (let i = 0; i < trades; i++) if (chance(pWin)) wins++;
    a.gross_pnl_usd += gross;
    a.llm_cost_usd += llm;
    a.infra_cost_usd += infra;
    const net = gross - llm - infra;
    a.net_pnl_usd += net;
    a.trade_count += trades;
    a._wins += wins;
    a.win_rate = a.trade_count ? a._wins / a.trade_count : 0;
    a._lastEpochNet = net;
    a._losingStreak = net < 0 ? a._losingStreak + 1 : 0;
    epochNet += net;
    epochLlm += llm;
    a.equity.push({ epoch: e, equity_usd: round(CAPITAL + a.net_pnl_usd) });

    // Strategist decision: roughly every other epoch, more often for cheap models.
    const callP = { "claude-haiku-5-5": 0.7, "claude-sonnet-5-5": 0.55, "claude-opus-5-5": 0.45 }[a.model];
    if (chance(callP)) {
      const s = strategistText(a, e, reg);
      const inTok = ri(1800, 4200), outTok = ri(180, 520);
      const cost = round(MODEL_COST[a.model] * r(0.25, 0.4), 4);
      decisions.push({
        epoch: e,
        at: iso(epochStart(e) + r(1, 22) * 3600e3),
        agent_id: a.id,
        model: a.model,
        reasoning: s.reasoning,
        action_signal: s.signal,
        config_changes: s.changes,
        cost_usd: cost,
        input_tokens: inTok,
        output_tokens: outTok,
      });
      Object.assign(a.genome.strategy_config, s.changes);
      if (Object.keys(s.changes).length && chance(0.2)) {
        const [k, v] = Object.entries(s.changes)[0];
        event(e, "strategist", a.id, `${a.name}'s strategist set ${k.replace(/_/g, " ")} to ${v} (${s.signal}).`, 12);
      }
    }
  }

  // --- settle: kill or pause
  for (const a of agents.filter((x) => x.status === "active" && x.birth_epoch < e)) {
    let cause = null;
    if (a.net_pnl_usd < -32) cause = a.gross_pnl_usd > 0 && a.llm_cost_usd > a.gross_pnl_usd ? "costs" : "drawdown";
    else if (a._losingStreak >= 3 && a.net_pnl_usd < 5) cause = "streak";
    else if (e - a.birth_epoch >= 6 && a.gross_pnl_usd > 0 && a.llm_cost_usd > a.gross_pnl_usd * 1.2 && a.net_pnl_usd < -8) cause = "costs";
    if (cause) {
      a.status = "dead";
      a.death_epoch = e;
      const label = CAUSES.find(([k]) => k === cause)[1];
      a.cause_of_death = `${label} (${usd(a.net_pnl_usd)} net)`;
      a.obituary = obituaryFor(a, cause, reg);
      const l = lessonFor(a, cause, reg);
      lessons.push({ epoch: e, agent_id: a.id, ...l });
      orchestratorCalls += 1;
      orchestratorSpend += 0.18;
      died.push(a.id);
      event(e, "death", a.id, `${a.name} died: ${a.cause_of_death.toLowerCase()}.`, 23.6);
      if (!firstFlags.death) {
        firstFlags.death = true;
        event(e, "milestone", a.id, `First extinction: ${a.name}. Its postmortem lesson was shared with every living agent.`, 23.7);
      }
      for (const anc of ancestors(a)) anc.clade_losses++;
      continue;
    }
    if (a._losingStreak >= 2 && a._pauseCount < 2 && a._pausedUntil < e - 2 && chance(0.6)) {
      a.status = "paused";
      a._pausedUntil = e + 1;
      a._pauseCount++;
      paused.push(a.id);
      event(e, "pause", a.id, `${a.name} paused for one epoch after ${a._losingStreak} losing epochs.`, 23.65);
    }
  }

  // --- clade credit: living descendants in profit this epoch credit ancestors
  for (const a of agents.filter((x) => x.status !== "dead" && x.birth_epoch < e)) {
    if (a._lastEpochNet > 0) for (const anc of ancestors(a)) anc.clade_wins++;
  }

  // --- reproduction
  const alive = agents.filter((x) => x.status !== "dead");
  if (e >= 3) {
    const eligible = alive.filter((x) => x.status === "active" && x.net_pnl_usd > 0 && e - x.birth_epoch >= 2);
    const slots = Math.max(0, Math.min(3, MAX_ALIVE - alive.length));
    // Births need room: the cap is what makes selection bite.
    const nProps = Math.min(slots, eligible.length, ri(2, 3));
    // Thompson sampling over clade records (HGM-style parent choice).
    const scored = eligible
      .map((x) => ({ x, s: betaSample(1 + x.clade_wins + Math.max(0, x.net_pnl_usd / 15), 1 + x.clade_losses) }))
      .sort((p, q) => q.s - p.s);
    for (let i = 0; i < nProps; i++) {
      const parent = scored[i].x;
      const isCross = chance(0.32) && eligible.length > 1;
      const second = isCross ? pick(eligible.filter((x) => x !== parent)) : null;
      const g = isCross ? crossover(parent, second) : mutate(parent, e);
      const pid = `pr-${String(nextProposal++).padStart(3, "0")}`;
      const parentEdge = expectedEdge(parent.task_type, parent.chain, parent.model, parent.genome.strategy_config, reg);
      const childEdge = expectedEdge(g.task, g.chain, g.model, g.config, reg);
      const improves = childEdge - MODEL_COST[g.model] / CAPITAL > parentEdge - MODEL_COST[parent.model] / CAPITAL;
      orchestratorCalls += 3;
      orchestratorSpend += 0.42;

      // Gates, in order.
      let rejected = null;
      const duplicate = agents.some((x) => x.status !== "dead" && x.niche === `${g.task}|${g.chain}|${g.model}` && JSON.stringify(x.genome.strategy_config) === JSON.stringify(g.config));
      if (duplicate || chance(0.07)) rejected = "novelty";
      else if (chance(0.09)) rejected = "quality";
      else if (chance(improves ? 0.05 : 0.22)) rejected = "adversarial";
      // Backtest replays parent and child on the same recent window. The child
      // must make money and beat its parent (backtest gate), by a margin bigger
      // than the noise (significance gate, z >= 1).
      const parentBt = round(CAPITAL * (parentEdge * 5 + 0.003 * gauss()) - MODEL_COST[parent.model] * 5);
      let btPnl, z;
      if (!rejected) {
        const roll = rand();
        if (roll < (improves ? 0.08 : 0.28)) {
          rejected = "backtest";
          btPnl = round(Math.min(parentBt - r(0.5, 6), r(-6, 2)));
          z = round((btPnl - parentBt) / (CAPITAL * 0.006), 2);
        } else if (roll < (improves ? 0.17 : 0.42)) {
          rejected = "significance";
          btPnl = round(Math.max(parentBt, 0) + r(0.2, 3));
          z = round(r(0.15, 0.95), 2);
        } else {
          btPnl = round(Math.max(parentBt, 0) + r(3, 14));
          z = round(r(1.05, 2.9), 2);
        }
      }
      const what = g.summary.replace(/\.$/, "");
      const rationale = isCross
        ? `${parent.name} (${usd(parent.net_pnl_usd)}) has the better strategy module; ${second.name} (${usd(second.net_pnl_usd)}) runs a strategist that has been right on ${ri(55, 78)}% of its config calls. Combining them should keep the edge and improve tuning.`
        : `${parent.name} is ${usd(parent.net_pnl_usd)} net over ${e - parent.birth_epoch} epochs in this ${reg} market. Proposed change: ${what.charAt(0).toLowerCase() + what.slice(1)}.`;
      const qualityNote = rejected === "novelty" ? null : rejected === "quality"
        ? pick(["The change contradicts one of the parent's high-confidence learned rules.", "Config values are inside the valid range but the combination makes the stop wider than the expected move.", "The prompt edit adds an instruction the strategist cannot act on with the inputs it sees."])
        : pick(["Coherent: the change follows from the parent's recent losses.", "Valid genome; one focused change with a clear reason.", "Passes schema and sanity checks; the new setting is within the range the parent already explored."]);
      const reached = (gate) => ["novelty", "quality", "adversarial", "backtest", "significance"].indexOf(rejected ?? "zzz") === -1 || ["novelty", "quality", "adversarial", "backtest", "significance"].indexOf(rejected) > ["novelty", "quality", "adversarial", "backtest", "significance"].indexOf(gate);
      const adv = reached("quality") && rejected !== "quality";
      const bull = adv ? pick([
        `The parent already profits in ${reg}; this change keeps its core and trims a known weakness.`,
        "Lower cost per epoch with the same signal source should lift net P&L directly.",
        "The new setting sits closer to where the parent's best epochs happened.",
      ]) : null;
      const bear = adv ? pick([
        `${reg === "bull" ? "Bull" : "These"} conditions flatter any long-biased change; this may be fitting the regime, not the task.`,
        "Two of the parent's best epochs were luck on a single large trade; the change is tuned to them.",
        "The model swap raises cost per epoch, and the backtest window is short.",
        "Tighter settings mean more trades and more fees; the gain could disappear after costs.",
      ]) : null;
      const synth = adv ? (rejected === "adversarial"
        ? "Bear case wins: the expected gain is inside the noise and the downside is concrete. Reject."
        : "Bull case holds on balance. Send to backtest with the bear case's concern noted.") : null;
      const backtest = reached("adversarial") && rejected !== "adversarial" ? { pnl_usd: btPnl, parent_pnl_usd: parentBt, z_score: z, trades: ri(8, 60) } : null;

      let child = null;
      if (!rejected) {
        child = makeAgent({
          task: g.task, chain: g.chain, model: g.model, config: g.config, prompt: g.prompt, rules: g.rules,
          parent, second, origin: isCross ? "crossover" : "mutation", epoch: e,
          name: childName(parent), diff: g.diff, summary: g.summary,
        });
        born.push(child.id);
        event(e, "birth", child.id, `${child.name} born by ${child.origin} from ${parent.name}${second ? ` and ${second.name}` : ""}.`, 23.8);
        if (isCross && !firstFlags.crossover) {
          firstFlags.crossover = true;
          event(e, "milestone", child.id, `First crossover: ${child.name} combines ${parent.name} and ${second.name}.`, 23.85);
        }
      } else {
        event(e, "proposal_rejected", parent.id, `Offspring of ${parent.name}${second ? ` x ${second.name}` : ""} rejected at the ${rejected} gate.`, 23.75);
      }
      proposals.push({
        id: pid,
        epoch: e,
        parent_id: parent.id,
        second_parent_id: second ? second.id : null,
        method: isCross ? "crossover" : "mutation",
        child_id: child ? child.id : null,
        verdict: rejected ? "rejected" : "approved",
        rejected_at: rejected,
        rationale,
        quality_note: qualityNote,
        bull_case: bull,
        bear_case: bear,
        synthesis: synth,
        backtest,
      });
    }
  }

  // --- epoch record
  const living = agents.filter((x) => x.status !== "dead" && x.birth_epoch <= e);
  peakAlive = Math.max(peakAlive, living.length);
  const nicheCounts = {};
  for (const a of living) nicheCounts[a.niche] = (nicheCounts[a.niche] ?? 0) + 1;
  const total = living.length || 1;
  const diversity = 1 - Object.values(nicheCounts).reduce((s, c) => s + (c / total) ** 2, 0);
  const share = {};
  for (const a of living) {
    const root = rootOf(a);
    share[root] = (share[root] ?? 0) + 1 / total;
  }
  for (const k of Object.keys(share)) share[k] = round(share[k], 4);
  const best = [...living].sort((p, q) => q.net_pnl_usd - p.net_pnl_usd)[0];
  epochsOut.push({
    epoch: e,
    start: iso(epochStart(e)),
    end: iso(epochEnd(e)),
    regime: reg,
    alive: living.length,
    born,
    died,
    paused,
    population_net_usd: round(agents.filter((x) => x.birth_epoch <= e).reduce((s, x) => s + x.net_pnl_usd, 0)),
    epoch_net_usd: round(epochNet),
    llm_cost_usd: round(epochLlm + orchestratorSpend - orchBefore),
    best_agent_id: best ? best.id : null,
    diversity: round(diversity, 3),
    niches_filled: Object.keys(nicheCounts).length,
    lineage_share: share,
  });

  // --- MAP-Elites archive: best agent ever seen in each niche
  const cells = [];
  for (const model of MODELS)
    for (const task of TASKS)
      for (const chain of CHAINS) {
        const inNiche = agents.filter((x) => x.niche === `${task}|${chain}|${model}` && x.birth_epoch <= e && x.equity.length);
        const elite = inNiche.sort((p, q) => q.net_pnl_usd - p.net_pnl_usd)[0];
        cells.push({ task_type: task, chain, model, elite_id: elite ? elite.id : null, fitness_usd: elite ? round(elite.net_pnl_usd) : null });
      }
  archive.push({ epoch: e, cells });
}
event(EPOCHS, "milestone", null, `Evolution ended after ${EPOCHS} epochs. Peak population was ${peakAlive} agents.`, 23.95);

// ---------------------------------------------------------------- holdout

function holdoutRun(task, chain, model, cfg) {
  let net = 0, trades = 0;
  for (let e = EPOCHS + 1; e <= EPOCHS + HOLDOUT_EPOCHS; e++) {
    const reg = regimeOf(e);
    const edge = expectedEdge(task, chain, model, cfg, reg);
    net += CAPITAL * (edge + TASK_NOISE[task] * gauss()) - MODEL_COST[model] - 0.06;
    const [lo, hi] = TASK_TRADES[task];
    trades += ri(lo, hi);
  }
  return { net: round(net), trades };
}
const finalLiving = agents.filter((x) => x.status !== "dead");
const evolved = finalLiving.map((a) => {
  const h = holdoutRun(a.task_type, a.chain, a.model, a.genome.strategy_config);
  return { agent_id: a.id, net_pnl_usd: h.net, trades: h.trades };
});
const seedsHo = seedGenomes.map((s) => {
  const h = holdoutRun(s.task, s.chain, s.model, s.config);
  return { agent_id: s.id, net_pnl_usd: h.net, trades: h.trades };
});
const mean = (xs) => round(xs.reduce((s, x) => s + x, 0) / Math.max(1, xs.length));
const hoStartPt = points.find((p) => p.epoch === EPOCHS + 1);
const hoPrev = points.filter((p) => p.epoch === EPOCHS).at(-1);
const hoLast = points.at(-1);
const bah = round(CAPITAL * 0.5 * (hoLast.sol / hoPrev.sol - 1) + CAPITAL * 0.5 * (hoLast.eth / hoPrev.eth - 1));

// ---------------------------------------------------------------- write

const totalLlm = agents.reduce((s, a) => s + a.llm_cost_usd, 0) + orchestratorSpend;
for (const a of agents) {
  a.gross_pnl_usd = round(a.gross_pnl_usd);
  a.llm_cost_usd = round(a.llm_cost_usd);
  a.infra_cost_usd = round(a.infra_cost_usd);
  a.net_pnl_usd = round(a.net_pnl_usd);
  a.capital_usd = round(CAPITAL + a.net_pnl_usd);
  a.win_rate = round(a.win_rate, 3);
  for (const k of Object.keys(a)) if (k.startsWith("_")) delete a[k];
}
events.sort((p, q) => (p.at < q.at ? -1 : p.at > q.at ? 1 : 0));
decisions.sort((p, q) => (p.at < q.at ? -1 : 1));

const created = "2026-11-28T12:00:00Z";
const bundle = {
  schema_version: 1,
  run: {
    id: "sample",
    title: "Sample data (layout preview)",
    created_at: created,
    mode: "simulation",
    seed: SEED,
    epoch_count: EPOCHS,
    epoch_hours: EPOCH_HOURS,
    market_source: "Synthetic regime-switching random walk (site/scripts/make-sample.mjs)",
    brain: "offline",
    orchestrator_model: "claude-sonnet-5-5",
    llm_spend_usd: round(totalLlm),
    llm_calls: decisions.length + orchestratorCalls,
    parent_selector: "clade",
    starting_capital_usd: CAPITAL * SEED_PLAN.length,
    notes: [
      "Generated sample for layout; not a real run.",
      "Market prices, P&L, strategist reasoning and gate verdicts were produced by a deterministic script, not by Claude and not by the Cambrian Go simulator.",
      "LLM costs shown are what the run would have been billed at list price; nothing was billed.",
    ],
  },
  market: { regimes, points, holdout_starts_at: hoStartPt.t },
  agents,
  epochs: epochsOut,
  events,
  decisions,
  proposals,
  lessons,
  archive,
  holdout: {
    start: iso(epochStart(EPOCHS + 1)),
    end: iso(epochEnd(EPOCHS + HOLDOUT_EPOCHS)),
    evolved,
    seeds: seedsHo,
    evolved_mean_usd: mean(evolved.map((x) => x.net_pnl_usd)),
    seeds_mean_usd: mean(seedsHo.map((x) => x.net_pnl_usd)),
    buy_and_hold_usd: bah,
  },
};

if (!existsSync(outDir)) mkdirSync(outDir, { recursive: true });
writeFileSync(join(outDir, "sample.json"), JSON.stringify(bundle) + "\n");

const indexPath = join(outDir, "index.json");
let index = { runs: [] };
if (existsSync(indexPath)) index = JSON.parse(readFileSync(indexPath, "utf8"));
index.runs = index.runs.filter((x) => x.id !== "sample");
index.runs.push({ id: "sample", title: bundle.run.title, file: "sample.json", created_at: created, mode: "simulation", brain: "offline" });
index.runs.sort((p, q) => (p.created_at < q.created_at ? 1 : -1));
writeFileSync(indexPath, JSON.stringify(index, null, 2) + "\n");

const dead = agents.filter((a) => a.status === "dead").length;
const rej = proposals.filter((p) => p.verdict === "rejected");
const byGate = {};
for (const p of rej) byGate[p.rejected_at] = (byGate[p.rejected_at] ?? 0) + 1;
console.log(
  `sample.json: ${agents.length} agents (${dead} dead, ${finalLiving.length} alive), ` +
    `max gen ${Math.max(...agents.map((a) => a.generation))}, ${proposals.length} proposals (${rej.length} rejected ${JSON.stringify(byGate)}), ` +
    `${decisions.length} decisions, ${lessons.length} lessons, crossovers ${agents.filter((a) => a.origin === "crossover").length}. ` +
    `Holdout evolved ${bundle.holdout.evolved_mean_usd} seeds ${bundle.holdout.seeds_mean_usd} b&h ${bah}.`,
);
