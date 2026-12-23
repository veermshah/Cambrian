# Cambrian MCP server

`cambrian-mcp` lets Claude (Claude Code or Claude Desktop) question the swarm
directly. It speaks the [Model Context Protocol](https://modelcontextprotocol.io)
over stdio (or streamable HTTP) and exposes nine read-only tools that turn a
run's raw history into short, readable answers: who died and why, who
descends from whom, which gate killed a proposal, what the strategists just
changed.

It reads one of two sources:

- **Run bundles** (default). The JSON files `cmd/sim` writes, such as
  `site/public/runs/sim-7-offline.json`. Works fully offline.
- **The live swarm API** (`-live`). The read-only REST API in
  `internal/api` (see [api.md](api.md)), authenticated with `X-Api-Key`.

Both are reshaped into the same model, so every tool works against either.

## Ask it things like

- "Why did Hallucigenia major die?"
- "Why did Pikaia serena die?" (it didn't; the tool says so and lists who did)
- "Show the lineage of the best agent."
- "What did the strategists change last epoch?"
- "Which gate rejects the most offspring, and why was prop-ag-004-dbd452ec rejected?"
- "Compare Waptia agilis with Waptia nocturna. How are they related?"
- "Did evolution beat the seeds on the sealed holdout?"
- "Rank the Haiku agents on Solana by win rate."

Agent arguments take a name (`Pikaia serena`, case-insensitive, typos
tolerated), an id (`ag-006`), or `best` for the top agent by net P&L. An
ambiguous name such as `pikaia` returns the candidates so Claude can retry.

## Build

```sh
make mcp                      # builds bin/cambrian-mcp
./bin/cambrian-mcp -check     # prints the run summary, proving the data loads
```

Or install the binary on its own:

```sh
go install github.com/veermshah/cambrian/cmd/cambrian-mcp@latest
```

## Install in Claude Code

From the repo root (use absolute paths so it works from any directory):

```sh
claude mcp add cambrian -- "$PWD/bin/cambrian-mcp" -runs "$PWD/site/public/runs"
```

Add `--scope project` to share it with the repo through `.mcp.json`, or
`--scope user` to have it everywhere. Then ask away, or run `/mcp` to see the
tools.

Against the live swarm (the key is passed through the environment, never as a
flag, so it stays out of process listings and shell history):

```sh
claude mcp add cambrian-live \
  -e CAMBRIAN_API_URL=https://swarm.example.com \
  -e CAMBRIAN_API_KEY="$CAMBRIAN_API_KEY" \
  -- /absolute/path/to/bin/cambrian-mcp -live
```

Over HTTP instead of stdio:

```sh
./bin/cambrian-mcp -http 127.0.0.1:8765 &
claude mcp add --transport http cambrian http://127.0.0.1:8765/mcp
```

## Install in Claude Desktop

Edit `claude_desktop_config.json` (macOS:
`~/Library/Application Support/Claude/claude_desktop_config.json`, Windows:
`%APPDATA%\Claude\claude_desktop_config.json`) and restart Claude Desktop:

```json
{
  "mcpServers": {
    "cambrian": {
      "command": "/absolute/path/to/cambrian/bin/cambrian-mcp",
      "args": ["-runs", "/absolute/path/to/cambrian/site/public/runs"]
    }
  }
}
```

For the live swarm:

```json
{
  "mcpServers": {
    "cambrian-live": {
      "command": "/absolute/path/to/cambrian/bin/cambrian-mcp",
      "args": ["-live"],
      "env": {
        "CAMBRIAN_API_URL": "https://swarm.example.com",
        "CAMBRIAN_API_KEY": "your-api-key"
      }
    }
  }
}
```

Keep that file private if it holds a real key.

## Tools

| Tool | What it answers |
|------|-----------------|
| `list_runs` | Which runs are available, newest first, with the default marked. |
| `run_summary` | Headline stats: population, net P&L, LLM spend, best agent, regimes, offspring gate funnel, sealed holdout verdict. |
| `leaderboard` | Agents ranked by net P&L or another metric (`gross`, `trades`, `win_rate`, `llm_cost`, `generation`, `birth`, `lifespan`, `name`), filtered by status, task, chain or model. |
| `get_agent` | One agent's profile: niche, P&L breakdown, equity sparkline, family, genome, latest strategist decisions. |
| `why_did_it_die` | Cause of death, what ate the money, losing streak and regime, obituary, lessons, last strategist decisions. Says so if the agent is alive. |
| `lineage` | Ancestors back to the seeds (with crossover second parents) and all descendants, as indented trees. |
| `proposal_trail` | Gate-by-gate verdicts (novelty, quality, adversarial, backtest, significance) for a proposal id, or for an agent's birth plus the proposals it parented. |
| `compare_agents` | How two agents are related, performance side by side, and a key-by-key genome diff, including the mutation applied at birth. |
| `recent_events` | Births, deaths, pauses, resumes, rejections and milestones by epoch, type or agent. `type=decision` groups strategist config changes by agent (last epoch by default). |

Every tool is annotated read-only. Each returns compact text for the model to
read and the same answer as structured content (with an output schema) for
programs.

Every tool takes an optional `run` id; without it, tools read the default run
(the newest, or the one set with `-run`).

## Example output

`why_did_it_die {"agent": "Hallucigenia major"}` against the recorded seed-7 run:

```text
Hallucigenia major (ag-003) died in epoch 19 (bull market): consecutive losing epochs
Lived      born e1, died e19 (19 epochs) as a gen 0 liquidity_provision agent on solana (sonnet)
Final      net -$0.03 = gross +$40.23 - LLM $0.20 - infra $38.43, on $1,000.00 capital, 21 trades, win rate 100%
Diagnosis  its trades made money (gross +$40.23) but costs of $38.62 (infra $38.43, LLM $0.20) pushed it under water
Equity     last 10 epochs ▁▁▁▁█▅▄▄▃▃  $997.41 (e10) to $999.97 (e19)
Streak     lost money in each of its last 5 epochs (e15 to e19) while the market was bull
Peak       $1,005.18 at e14, $5.21 below that at death

Obituary: [offline] Hallucigenia major, a generation 0 liquidity provision agent on solana (Sonnet), died of five losing epochs in a row after 19 epochs with net -$0.03 and $0.20 of LLM spend.

Lessons the swarm recorded
  [regime mismatch, e19] [offline] A liquidity provision strategy on solana that keeps losing as the regime turns should cut size early rather than wait for its old market to return.

Last strategist decisions (5 of 57)
  e18 09:45  continue  range_width_pct=0.2052
      [offline stand-in] price drifting; widening band from 17.8% to stay in range
  ...
```

`lineage {"agent": "Waptia ignea"}`:

```text
Lineage of Waptia ignea (ag-007) in run sim-7-offline

Ancestry: none, Waptia ignea is a seed.

Descendants (9, 9 alive, down to generation 3)
Waptia ignea (ag-007)  gen 0, seed, active, +$56.73
├── Waptia vernalis (ag-011)  gen 1, mutation, born e9, active, +$17.56
│   ├── Waptia nuda (ag-014)  gen 2, mutation, born e13, active, +$8.27
│   │   └── Waptia agilis (ag-021)  gen 3, mutation, born e20, active, +$1.09
│   ├── Waptia audax (ag-017)  gen 2, mutation, born e16, active, -$5.80
│   └── Waptia fortis (ag-019)  gen 2, mutation, born e17, active, -$1.14
├── Waptia obscura (ag-015)  gen 1, mutation, born e13, active, +$11.12
│   └── Waptia nocturna (ag-018)  gen 2, mutation, born e16, active, -$21.88
├── Waptia lenta (ag-016)  gen 1, mutation, born e14, active, +$24.29
└── Waptia avida (ag-022)  gen 1, mutation, born e20, active, -$4.39
```

## Flags and environment

| Flag | Meaning |
|------|---------|
| `-runs LOC` | Bundles to read: a directory (uses its `index.json`, else every bundle in it), an `index.json`, one bundle file, or an http(s) URL to any of those. |
| `-run ID` | Default run for tools called without `run`. Default: newest. |
| `-live` | Read the live swarm API instead of bundles. |
| `-api-url URL` | Live API base URL; overrides `CAMBRIAN_API_URL`. |
| `-http ADDR` | Serve streamable HTTP at `http://ADDR/mcp` (plus `/healthz`) instead of stdio. Bind to `127.0.0.1` unless you mean to expose it. |
| `-check` | Load the source, print `run_summary`, exit. Handy in CI and when wiring a client. |
| `-v` | Log SDK activity to stderr. |

When `-runs` is not given, the server uses, in order: `$CAMBRIAN_RUNS`,
`./site/public/runs` if it exists (running from a checkout), then the deployed
site's index at `https://cambrian-phi.vercel.app/runs/index.json`. Local
sources are checked at startup; a URL is fetched on the first tool call and
cached for the life of the process.

`CAMBRIAN_API_URL` and `CAMBRIAN_API_KEY` configure `-live`. The key is sent
only as the `X-Api-Key` header. It is never logged, never printed, and never
included in error messages.

## Live mode notes

The REST API exposes agents, lineage, epochs, postmortems, offspring proposals
and evolution events, and the server stitches them into the same shape as a
bundle (deaths come from postmortems, births and crossover parents from the
evolution log, birth and death epochs from timestamps). It does not expose
strategist decisions, per-epoch equity curves or the niche archive, so
`recent_events type=decision` and the equity lines are empty in live mode and
`run_summary` says so. Live data is cached for 15 seconds so a burst of tool
calls costs one round of API requests.

## Development

```sh
go test ./internal/mcpserver/... ./cmd/cambrian-mcp/...
go test -v -run TestEndToEndInMemory ./internal/mcpserver/   # prints every tool's output
```

The tests cover every tool against the recorded `sim-7-offline` bundle (and
a generated, crossover-heavy `sample` fixture in `internal/mcpserver/testdata`), an end-to-end session over the SDK's
in-memory transport, a real stdio subprocess, the streamable HTTP mode, and
the live source against the real `internal/api` server with API-key auth. No
test touches the network.

`internal/mcpserver/bundle.go` mirrors `internal/sim/bundle.go` instead of
importing it, which keeps the binary free of the simulator's chain clients.
`TestBundleSchemaInSync` fails if the two drift, and `TestLiveWireTypesInSync`
does the same for the live API's response types.
