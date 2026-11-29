# Run Cambrian on your Mac against devnet

This is the first on-chain test: the real swarm, with real RPC calls to
Solana devnet and Base Sepolia, on your own machine. It costs nothing. Test
coins come from faucets and Claude is optional.

It takes about 15 minutes.

## What you need

- Go 1.25 or newer (`brew install go`)
- Docker Desktop, for Postgres and Redis
- `openssl` (already on macOS)
- Optional: a Claude API key. Without one, agents still trade on their fast
  loop and log that their strategist is unavailable.

## 1. Start Postgres and Redis

```sh
git clone https://github.com/veermshah/Cambrian.git
cd Cambrian
docker compose up -d
```

## 2. Configure

```sh
cp .env.example .env
```

Edit `.env` and set:

```sh
NETWORK=devnet
DATABASE_URL=postgres://cambrian:cambrian@localhost:5432/cambrian?sslmode=disable
REDIS_URL=redis://localhost:6379/0
MASTER_ENCRYPTION_KEY=   # paste the output of: openssl rand -hex 32
API_KEY=                 # paste the output of: openssl rand -hex 24
ANTHROPIC_API_KEY=       # optional
LLM_SPEND_CAP_USD=5      # keeps a test run cheap
```

Then load it into your shell:

```sh
set -a; source .env; set +a
```

## 3. Create the database, wallets and agents

```sh
go run ./cmd/swarm              # applies migrations, then stops: no treasury yet
go run ./cmd/init-treasury      # creates the Solana and Base wallets (keys encrypted)
go run ./cmd/devnet-fund        # airdrops devnet SOL; prints the Base Sepolia faucet step
cp seed.yaml.example seed.yaml
go run ./cmd/seed-nodes seed.yaml
```

If the airdrop is rate limited, wait a minute and run `devnet-fund` again,
or use https://faucet.solana.com with the address it prints.

## 4. Run the swarm

```sh
go run ./cmd/swarm
```

In a second terminal:

```sh
set -a; source .env; set +a
curl localhost:8080/healthz
curl -H "X-Api-Key: $API_KEY" localhost:8080/api/agents
```

## What to look for

- `swarm.boot.runtime_ok` with `agents_started` above 0. Eight is the full
  seed.
- `monitor_tick_failed` lines tell you which RPC or API call failed and why.
  A few are normal on the public endpoints; a steady stream means a rate
  limit, and a free Helius key in `HELIUS_DEVNET_URL` fixes it.
- After the first epoch (one hour by default; set `EPOCH_INTERVAL=10m` to
  see it sooner), `/api/epochs` and `/api/evolution` fill in.

## What this run does and does not prove

It proves the swarm boots, reads both chains, prices trades, settles
epochs, and breeds and kills agents on live data. Momentum, liquidity and
yield agents record paper trades even on devnet. Only liquidation hunting
sends transactions, and devnet lending markets rarely have positions to
liquidate. Prices come from Jupiter and ParaSwap mainnet quotes, because
neither aggregator quotes testnets.

## Stop and clean up

`Ctrl+C` stops the swarm. `docker compose down -v` deletes the local
database. Devnet coins have no value.

## Kill switch

Any time, from the repo with `.env` loaded:

```sh
go run ./cmd/killswitch on "testing"   # every agent stops within seconds
go run ./cmd/killswitch status
go run ./cmd/killswitch off
```
