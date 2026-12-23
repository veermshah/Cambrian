# Cambrian

A self-evolving swarm of DeFi trading agents on Solana and Base, written in Go.

[![Hand-tinted engravings of Cambrian animals, one for each trading agent, swim, divide and die out](docs/film-preview.webp)](https://www.veermshah.com/projects/cambrian/#film)

[Watch the film with sound](https://www.veermshah.com/projects/cambrian/#film) (0:45).

Each agent is a **genome**: a task (yield rotation, liquidity provision,
liquidation hunting, momentum), a chain, an LLM strategist with its own prompt
and model, economic parameters, and learned rules. Agents trade on a fast
deterministic loop and are tuned by a slow LLM loop. Once an epoch, an
orchestrator settles every agent's books, kills or pauses the ones that lose
money, and lets profitable ones reproduce by mutating or crossing over their
genomes. Offspring are screened by an LLM quality check, an adversarial
bull/bear review, and a backtest before they get capital.

The system targets **devnet / testnet only** (Solana devnet, Base Sepolia).
Mainnet is gated behind the validation suite described below.

![A recorded run: the family tree grows epoch by epoch, lineages branch and die, and each death leaves a postmortem](docs/demo.gif)

**Watch it at [cambrian-phi.vercel.app](https://cambrian-phi.vercel.app).** The site in [`site/`](site/)
shows the live swarm trading on real prices with pretend money, lets you grow
a swarm of your own in the browser (the Go simulator compiled to WebAssembly),
and replays recorded runs: the family tree, each agent's life, every rejected
child with its reason, and the sealed holdout at the end.

## Ways to run it

| Mode | Cost | What it proves | Guide |
|---|---|---|---|
| Simulator, offline brain | free | the full evolutionary loop, deterministic per seed | `make sim` |
| Simulator, Claude brain | a few dollars of API credit, capped | every decision, review and obituary written by Claude | `make sim` with a key, or the **Record a Claude run** GitHub Action |
| Live swarm on devnet | free | real RPC reads on Solana devnet and Base Sepolia, epochs, breeding and deaths | [docs/run-on-your-mac.md](docs/run-on-your-mac.md) |
| Live swarm, read-only mainnet | about $10 a month hosted | real mainnet prices and lending books, paper trades, a public live feed | [docs/deploy.md](docs/deploy.md) |
| Real money | not enabled | see what is in place and what is left | [docs/mainnet-readiness.md](docs/mainnet-readiness.md) |

## Ask Claude about the swarm (MCP)

`cmd/cambrian-mcp` is an MCP server on the official Go SDK. Point Claude Code
or Claude Desktop at it and ask questions in plain words: "why did
Hallucigenia major die?", "show the lineage of the best agent", "which gate
rejects the most offspring?". It reads recorded runs offline, or the live
swarm's API with `-live`.

```sh
make mcp
claude mcp add cambrian -- "$PWD/bin/cambrian-mcp" -runs "$PWD/site/public/runs"
```

Nine read-only tools: `list_runs`, `run_summary`, `leaderboard`, `get_agent`,
`why_did_it_die`, `lineage`, `proposal_trail`, `compare_agents` and
`recent_events`. Details in [docs/mcp.md](docs/mcp.md).

## How evolution works

1. **Parent selection.** Parents are drawn by clade-metaproductivity
   Thompson sampling, from the Huxley-Gödel Machine: an agent is scored by
   how well its whole subtree of descendants has done, not only by its own
   P&L, so lineages that keep producing good children get explored.
2. **Variation.** Mutation and crossover over the whole genome: task
   config, chain, model, strategist prompt, bandit policies and learned
   rules. With a Claude key, a reflective mutation step (from GEPA) reads
   the parent's recent decisions and postmortems and rewrites its prompt.
3. **Gates.** A child must pass a novelty check (no near-duplicates of the
   archive), an LLM quality check, an adversarial bull/bear review, and a
   paired backtest against its parent that rejects significantly worse
   children (z < -1).
4. **Archive.** Elites live in a MAP-Elites grid keyed by task, chain and
   model, so the swarm keeps diverse specialists instead of one winner.
5. **Death.** Agents are killed on drawdown or losing streaks (unless their
   lifetime P&L is still positive), and each death writes a postmortem
   lesson that descendants inherit.
6. **Sealed holdout.** After the run, archive elites and the original seeds
   trade the same final market window that no agent ever saw, at equal
   headcount and capital.

## Claude as the brain

Strategists, the orchestrator and offspring reviews all run on Claude
through the official Go SDK. Set one key and every agent uses it:

```sh
ANTHROPIC_API_KEY=sk-ant-...      # never commit this
ORCHESTRATOR_MODEL=claude-opus-5-5
LLM_SPEND_CAP_USD=20              # hard stop for each calendar month
LLM_EFFORT=low
```

- **Model mix by job.** Seed strategists run on `claude-haiku-5-5` for
  routine calls, a few on `claude-sonnet-5-5`; reviews and the
  orchestrator use `claude-opus-5-5`. Model choice is part of the genome,
  so evolution decides whether a bigger brain pays for itself.
- **Prompt caching.** The strategist contract and genome prompt are sent as
  a cached system block, so repeat calls bill cached input at a fraction
  of the price.
- **Cost tracking.** Every call is priced from its token usage (fresh,
  cache write and cache read) and charged to the agent's own ledger.
- **Spend cap.** `LLM_SPEND_CAP_USD` stops all LLM calls once reached;
  trading continues on the deterministic loop.
- **No key, still runs.** Without a key, agents boot and trade on their
  fast loop and strategist cycles log that the model is unavailable.

A Claude Max plan includes monthly API credit: claim it in claude.ai under
Settings > Billing, link it to a Claude Console organization, create a key
there, and set a workspace spend limit in the Console as a second guard.

### Record a Claude run for the site

Add the key as a repository secret named `ANTHROPIC_API_KEY` (Settings >
Secrets and variables > Actions), then run **Record a Claude run** from the
Actions tab. It runs the simulator with Claude under a spend cap (default
$10) and opens a pull request with the run; merging it publishes the run on
the site. The workflow appears in the Actions tab once it is on the default
branch.

## Simulator

`cmd/sim` runs the full evolutionary loop over a synthetic,
regime-switching market (bull, bear, crash, chop, recovery) with shared
chains, so agents compete for the same liquidations. It is deterministic
for a given seed and writes a run bundle the site renders.

```sh
make sim                                    # seed 7, offline brain
go run ./cmd/sim -seed 3 -brain claude -budget 5   # real Claude calls, capped at $5
```

`-brain offline` uses a labelled, deterministic stand-in for the LLM so
runs cost nothing; `-brain claude` uses your key and stops at `-budget`.

### Results so far

With the offline brain, across seeds 1 to 8 (seed 7 picked as the default
before any results), evolved elites beat the original seeds on the sealed
10-day holdout in 4 of 8 runs. In the default seed 7 run the seeds won:
evolved mean +$6.39 against seeds +$10.37 per $1,000 agent, with
buy-and-hold at -$0.14. So far evolution reliably finds strategies that
survive and beat holding, but not yet ones that beat their hand-written
ancestors out of sample. Runs with the Claude brain are the next test.

## Research behind the changes

| Idea | Source | Status |
|---|---|---|
| Clade-metaproductivity parent selection | Huxley-Gödel Machine, [arXiv 2510.21614](https://arxiv.org/abs/2510.21614) | Adopted |
| Novelty rejection of near-duplicate children | ShinkaEvolve, [arXiv 2509.19349](https://arxiv.org/abs/2509.19349) | Adopted (its LLM-mutator bandit skipped) |
| Significance-gated archive, sealed holdout | Gated semantic MAP-Elites, [HF papers 2607.13683](https://huggingface.co/papers/2607.13683) | Adopted |
| Reflective prompt mutation | GEPA, [arXiv 2507.19457](https://arxiv.org/abs/2507.19457) | Adopted when a Claude key is set |
| Lessons from failures, inherited | ReasoningBank-style postmortems | Adopted |
| Agents competing on a shared market | Digital Red Queen, [arXiv 2601.03335](https://arxiv.org/abs/2601.03335) | Partly: shared liquidation book |
| Helpful/harmful counters on playbook items | ACE, [arXiv 2510.04618](https://arxiv.org/abs/2510.04618) | Not yet |
| Harness matters more than the model | LiveTradeBench [arXiv 2511.03628](https://arxiv.org/abs/2511.03628), Agent Market Arena [arXiv 2510.11695](https://arxiv.org/abs/2510.11695) | Shapes the design: the model is one gene among many |
| A2A protocol, Solana Agent Kit, x402, agentic wallets | various | Skipped: no testnet path or not a fit for a Go single binary |

## Architecture

```mermaid
flowchart LR
    subgraph boot["cmd/swarm (single process)"]
        CFG[config] --> RT
        RT["runtime.SwarmRuntime<br/>one NodeRunner per agent"]
        ORCH["orchestrator.RootOrchestrator<br/>epoch cron"]
        PC["backtesting.PriceCollector"]
        API["api.Server<br/>REST + WebSocket"]
        TG["notifications.Telegram"]
    end

    subgraph node["NodeRunner (per agent)"]
        MON["monitor loop<br/>Task.RunTick + TickBandit"]
        STRAT["strategist loop<br/>agent.Strategist (LLM)"]
        STRAT -- config adjustments --> MON
    end
    RT --> node

    MON --> TASKS["agent/tasks<br/>cross_chain_yield · liquidity_provision<br/>liquidation_hunting · momentum"]
    TASKS --> SEC["security<br/>tx validator · allowlists · AES-GCM keys"]
    SEC --> CHAIN["chain<br/>Solana: Jupiter, Kamino, marginfi<br/>Base: 1inch, Aave, Morpho"]
    TASKS --> PRICES["chain.PriceCache<br/>singleflight, 30s TTL"]
    PC --> PRICES
    STRAT --> LLM["llm<br/>Anthropic · OpenAI · cost tracking"]

    ORCH --> EVO["evolution · crossover<br/>quality check · adversarial review<br/>economics · treasury sweeps · budget<br/>kill/pause · postmortems · diversity"]
    EVO --> BT["backtesting.Engine<br/>mock chain replay"]
    EVO --> LLM

    MON & STRAT & ORCH --> PG[("Postgres<br/>agents, trades, ledgers,<br/>lineage, epochs, prices")]
    RT & ORCH & TG & API <--> RD[("Redis<br/>lifecycle events,<br/>intel bus")]
    RD --- INTEL["intelligence<br/>signal bus · accuracy tracker<br/>knowledge graph"]
    API --> PG
```

### Packages

| Package | Role |
|---|---|
| `cmd/swarm` | Boots every subsystem: migrations, DB pool, Redis, LLM clients, chain clients, runtime, price collector, Telegram, API server, epoch cron. Graceful shutdown on SIGINT/SIGTERM. |
| `cmd/init-treasury` | Creates the root Solana and Base treasury wallets (keys encrypted at rest). Idempotent. |
| `cmd/devnet-fund` | Airdrops devnet SOL to the treasury; prints Base Sepolia faucet instructions. |
| `cmd/seed-nodes` | Inserts the first generation of agents from `seed.yaml`. Idempotent. |
| `cmd/sim` | Runs the evolutionary loop over a simulated market and writes a run bundle for the site. |
| `cmd/cambrian-mcp` | MCP server so Claude can question runs and the live swarm. |
| `cmd/killswitch` | Halts or resumes all trading in a running swarm. |
| `internal/agent` | Genome model and validation, Thompson-sampling `TickBandit`, LLM strategist contract, learned rules with confidence and eviction. |
| `internal/agent/tasks` | The four strategies behind a common `Task` interface and a hot-reloadable registry. |
| `internal/runtime` | `SwarmRuntime`, per-agent `NodeRunner` (monitor + strategist loops), shared LLM scheduler, shadow-node hibernation, global circuit breaker. |
| `internal/orchestrator` | Per-epoch flow: settle ledgers, deterministic kill/pause, offspring pipeline (solvency, quality, adversarial, backtest), mutation and crossover, profit sweeps, monthly budget fallback ladder, postmortems, diversity scoring. |
| `internal/chain` | `ChainClient` interface with Solana and Base implementations, DEX and lending adapters, shared price cache. |
| `internal/llm` | Claude client on the official Anthropic Go SDK (prompt caching, effort, server-side fallback), optional OpenAI client, model registry, per-call cost accounting and spend cap, fake client for tests. |
| `internal/sim` | Regime-switching market generator, shared simulated chains, run recorder and the bundle schema the site reads. |
| `site/` | The Next.js website: live swarm, browser simulator, recorded runs. |
| `cmd/sim-wasm` | The simulator compiled for the browser. Rebuild with `make wasm`. |
| `internal/intelligence` | Typed Redis pub/sub for agent signals, per-agent signal accuracy (agents that are right get more weight), market knowledge graph with decay and contradiction handling. |
| `internal/backtesting` | Price history collector and a replay engine over a mock chain. |
| `internal/security` | AES-256-GCM key manager, log redactor, pre-flight transaction validator with per-chain destination allowlists. |
| `internal/api` | Read-only Gin REST API and WebSocket event relay, gated by `X-Api-Key`. See [`docs/api.md`](docs/api.md). |
| `internal/db` | pgx pool, golang-migrate migrations, queries. |
| `internal/notifications` | Throttled Telegram alerts and a daily digest. |

### One epoch

1. Each agent's ledger is settled: realized P&L minus its own LLM, RPC and infra costs.
2. A deterministic policy kills or pauses agents that breach loss or health limits.
3. Healthy, solvent agents whose reproduction policy allows it propose offspring.
4. Each offspring is a mutation (numeric config perturbation, rarer prompt, model, chain or task swaps) or a module-level crossover of two parents.
5. Offspring go through a solvency check, an LLM quality check, a bull/bear/synthesis review, and a backtest before they are spawned.
6. Killed agents get an LLM postmortem that categorizes the failure.
7. Profits are swept up to the parent and the root treasury; the epoch is logged and published.

## Running it

### Prerequisites

- Go 1.25+
- Postgres 16 and Redis 7 (local, or hosted: the code was developed against Supabase and Upstash)
- Optional: Anthropic and/or OpenAI API keys, Helius (Solana devnet) and Alchemy (Base Sepolia) RPC URLs, a Telegram bot

### Local Postgres and Redis

```sh
docker compose up -d           # Postgres on :5432, Redis on :6379
```

### Configure

```sh
cp .env.example .env
# Required: NETWORK, DATABASE_URL, REDIS_URL, MASTER_ENCRYPTION_KEY, API_KEY
#   MASTER_ENCRYPTION_KEY=$(openssl rand -hex 32)
#   API_KEY=$(openssl rand -hex 24)
# For the compose services:
#   DATABASE_URL=postgres://cambrian:cambrian@localhost:5432/cambrian?sslmode=disable
#   REDIS_URL=redis://localhost:6379/0
set -a; source .env; set +a
```

| Variable | Required | Purpose |
|---|---|---|
| `NETWORK` | yes | `devnet` or `mainnet` |
| `DATABASE_URL` | yes | Direct Postgres connection, used for migrations |
| `DATABASE_POOL_URL` | no | Pooled connection for the app (falls back to `DATABASE_URL`) |
| `REDIS_URL` | yes | `redis://` or `rediss://` (TLS) |
| `MASTER_ENCRYPTION_KEY` | yes | 64 hex chars; encrypts wallet keys at rest |
| `API_KEY` | yes | Required in `X-Api-Key` on every API request |
| `ANTHROPIC_API_KEY` | no | Claude, the main brain for strategists, reviews and the orchestrator |
| `OPENAI_API_KEY` | no | Optional fallback models; offered to evolution only when set |
| `ORCHESTRATOR_MODEL` | no | Model for epoch-level decisions (default `claude-opus-5-5`) |
| `LLM_SPEND_CAP_USD` | no | Hard cap on LLM spend per calendar month, kept in Postgres (default 20) |
| `LLM_EFFORT` | no | Thinking effort for Claude 5.5 models (default `low`) |
| `HELIUS_DEVNET_URL`, `ALCHEMY_BASE_SEPOLIA_URL` | no | Chain RPCs; defaults to public devnet endpoints |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | no | Alerts and daily digest |
| `MONTHLY_BUDGET_USD` | no | Spend cap for LLM + infra + RPC (default 100) |
| `LOG_LEVEL` | no | `debug`, `info` (default), `warn`, `error` |
| `API_ADDR` | no | API bind address (default `:8080`) |
| `EPOCH_INTERVAL` | no | Epoch cadence as a Go duration (default `24h`) |
| `PAPER_NOTIONAL_USD` | no | Paper money each agent trades with (default 1000) |
| `MIN_POPULATION`, `MAX_POPULATION` | no | Founders arrive below the first, newcomers displace the weakest at the second (default 6 and 16) |
| `BASE_SEPOLIA_FAUCET_KEY` | no | Used only by `cmd/devnet-fund` |

### Boot the swarm

```sh
go run ./cmd/swarm                    # first run applies migrations, then exits: treasury not initialized
go run ./cmd/init-treasury            # create root wallets
go run ./cmd/devnet-fund              # airdrop devnet SOL, print Base faucet steps
cp seed.yaml.example seed.yaml
go run ./cmd/seed-nodes seed.yaml     # 3 funded + 5 shadow agents across all tasks and both chains
go run ./cmd/swarm                    # boots everything; API on :8080
```

```sh
curl localhost:8080/healthz
curl -H "X-Api-Key: $API_KEY" localhost:8080/api/agents
```

### Docker image

```sh
make docker                           # builds cambrian:dev (static binaries on scratch)
docker run --env-file .env -p 8080:8080 cambrian:dev
```

## Testing

```sh
go vet ./...
go test ./...
```

Current result: `go vet` clean; `go test ./...` passes in all 17 packages that have tests, with
637 passing tests and subtests and 17 skips. The skips are tests that need a
running Docker daemon (Postgres via testcontainers) or live devnet, LLM and
Telegram credentials; they print the missing requirement. With credentials:

```sh
make e2e-live                         # E2E=1 go test -v ./tests/e2e/...
INTEGRATION=1 go test ./internal/chain/...
```

`tests/e2e` holds the acceptance suite tracked in
[`docs/devnet-validation-report.md`](docs/devnet-validation-report.md): 18
pure-logic suites pass (evolution, bandit convergence, learned rules,
knowledge graph, signal accuracy, budget, hibernation, diversity, hot reload,
transaction validation); 5 live suites are waiting on a full devnet run.

CI runs `go vet` and `go test` on every push and pull request; GitHub runners have Docker, so the
Postgres-backed tests in `internal/db` run there too.

## Design decisions

- **The LLM never builds transactions.** Strategists only return bounded config adjustments, which each task clamps. Every outbound transaction is simulated and checked against slippage limits and a per-chain destination allowlist before signing. This limits what a prompt-injected or confused model can do.
- **Two loops per agent.** Trading runs on a cheap deterministic monitor loop with a Thompson-sampling bandit over micro-policies; the expensive LLM runs on a slow loop. Most ticks cost zero tokens.
- **Agents pay for their own thinking.** Each agent's ledger is charged for its LLM, RPC and infra costs, so selection favors strategies that are profitable net of inference, not just on gross P&L.
- **Shadow nodes and hibernation.** New offspring paper-trade before receiving capital. Shadow nodes sleep between strategist windows; the test suite checks this saves at least 60% versus always-on.
- **Budget fallback ladder.** As monthly spend approaches the cap, the swarm reduces strategist frequency, then disables shadow strategists, then freezes reproduction, while deterministic trading keeps running.
- **Diversity pressure.** A Gini-Simpson score over (task, chain, model) triples gives rare genomes a small boost, and crossover lets the weaker parent win a module 20% of the time, so the swarm does not collapse onto one lineage.
- **Single binary, explicit dependencies.** Everything runs in one process under an `errgroup`; subsystems receive their dependencies through interfaces, so each has fakes (`chain/fake.go`, `llm/fake.go`, `redis/fake.go`) and the suite runs offline.

## Limitations

- **Live devnet trading is not yet verified.** The swarm boots, starts its agents and serves the API locally, but the live acceptance suites have not run, so there are no on-chain trading results. Testnet nodes paper-trade at mainnet prices, because Jupiter and 1inch only quote mainnet.
- **Simulated market.** Run bundles come from a synthetic market, not historical data, and the offline brain is a stand-in for Claude.
- `cmd/backtest` is a placeholder; backtests run inside the offspring pipeline and the simulator. `docs/api.md` mentions a `cmd/kill-agent` command that does not exist yet.
- Testnet DEX and lending liquidity is thin and unlike mainnet, so devnet P&L will not say much about real-market fitness.
- Single process: no horizontal scaling or leader election for the epoch cron.

## License

MIT
