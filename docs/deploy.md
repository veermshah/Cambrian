# Host a live read-only swarm on mainnet

`NETWORK=mainnet-readonly` runs the real swarm against Solana and Base
mainnet: real prices, real lending books, real yields. The chain clients it
builds cannot send a transaction (`chain.ReadOnly`), so every trade is a
paper trade. Paper liquidations book a tenth of the bonus, because real
liquidations mostly go to faster bots.

## Free: Render (running now)

`render.yaml` is a Render Blueprint for a free web service and a free
Key Value. Postgres is on Neon's free plan; set its connection string as
`DATABASE_URL` in the Render dashboard (the Blueprint marks it
`sync: false`). The service's start command (`cmd/start`)
applies migrations, creates the treasury rows, seeds
`seed.small.yaml.example`, then runs the swarm, so a fresh database needs
no manual steps. Every step is idempotent, so restarts are safe.
Render generates `MASTER_ENCRYPTION_KEY` and `API_KEY`; neither is in the
repo.

Live feed: `https://cambrian.onrender.com/public/live`. The site reads it
when `NEXT_PUBLIC_LIVE_FEED_URL` is set on the Vercel project.

Free-tier limits (render.com/docs/free, Nov 29, 2026):

- **Sleep:** the service sleeps after 15 minutes without inbound
  requests and takes about a minute to wake. While asleep the agents do
  not tick, but nothing is lost: positions, books and the epoch schedule
  live in Postgres, so an epoch that came due while asleep runs about two
  minutes after the next wake. The site's Vercel cron (`site/vercel.json`,
  route `/api/wake`) keeps it up from 13:00 to midnight UTC. That is 11
  hours a day, which fits inside Neon's 100 compute-hours a month.
- **Hours:** 750 free instance hours a month per workspace, shared by
  every free web service in it. Round the clock would use all of them.
- **Postgres (Neon free):** 1 GB of storage and 100 compute-hours a
  month. The compute sleeps after 5 idle minutes, so it only runs while
  the swarm is awake. If the month's hours run out, Neon pauses the
  database until the next month instead of billing. Render's own free
  Postgres expires after 30 days, which is why it isn't used.
- **Key Value:** nothing persists across restarts. The swarm only uses it
  for pub/sub and the kill switch, so a restart clears a set kill switch.
- **Memory:** 512 MB. Finding liquidations means scanning every
  lending account of a protocol, which needs far more, so
  `LENDING_SCAN=off` leaves the liquidation hunter idle here.
- **Traffic:** Render may suspend a free service with unusually high
  outbound traffic. `MONITOR_INTERVAL=60s` keeps it at one quote per
  agent per minute.

To add Claude, set `ANTHROPIC_API_KEY` on the service's Environment page.
`LLM_SPEND_CAP_USD` (default 20 for the live swarm) is a cap per calendar
month: spend is stored in Postgres, so restarts do not reset it. No visitor
to the site can trigger a Claude call.

### How a live epoch works

One epoch is one day (`EPOCH_INTERVAL`). At each epoch the swarm closes
every agent's books (change in equity, minus fees, Claude calls and rent),
kills agents that kept losing, promotes shadows whose last three
epochs all made money, breeds one child from a parent that can
afford it, and tops the population up with founders if it fell below
`MIN_POPULATION`. Every agent paper-trades `PAPER_NOTIONAL_USD`. At
`MAX_POPULATION` a newborn takes the place of the weakest agent. Without a
Claude key the two model-run checks are skipped and postmortems are written
from the ledger by rule; the feed says which.

## Paid: Railway

### Cost

| Item | Monthly | Notes |
|---|---|---|
| Railway Hobby | $5 plan, includes $5 of usage | swarm + Postgres + Redis in one project |
| Usage above the included $5 | about $5 | estimate for a 512 MB service plus small Postgres and Redis |
| Solana RPC | $0 | Helius free tier (1M credits, 10 requests per second) |
| Base RPC | $0 | public endpoint, or a free Alchemy key |
| Jupiter quotes | $0 | free API key from portal.jup.ag |
| Claude | from the Max plan credit | `LLM_SPEND_CAP_USD` caps it |

So about $10 a month, or about four months inside a $50 budget. Prices
are from the providers' pages on Nov 28, 2026; check them before signing up.

### Steps

1. Create a Railway project from this GitHub repo. `railway.json` builds the
   Dockerfile and health-checks `/healthz`.
2. Add Railway's Postgres and Redis services to the project.
3. Set these variables on the Cambrian service:

   ```sh
   NETWORK=mainnet-readonly
   DATABASE_URL=${{Postgres.DATABASE_URL}}
   REDIS_URL=${{Redis.REDIS_URL}}
   MASTER_ENCRYPTION_KEY=   # openssl rand -hex 32, generated on your machine
   API_KEY=                 # openssl rand -hex 24
   ANTHROPIC_API_KEY=
   LLM_SPEND_CAP_USD=20
   HELIUS_MAINNET_URL=      # from your Helius dashboard
   JUPITER_API_KEY=
   PUBLIC_FEED=1
   EPOCH_INTERVAL=24h
   ```

4. The first deploy applies migrations and stops because there is no
   treasury yet. From your Mac, with the Postgres public URL from Railway as
   `DATABASE_URL` and the same `MASTER_ENCRYPTION_KEY`:

   ```sh
   go run ./cmd/init-treasury
   cp seed.small.yaml.example seed.yaml
   go run ./cmd/seed-nodes seed.yaml
   ```

   The treasury wallets are never funded in this mode.

5. Redeploy. `GET /public/live` on the service's domain now serves the live
   leaderboard to the showcase site; set `NEXT_PUBLIC_LIVE_FEED_URL` on the
   Vercel project to that URL to turn the site's live panel on.

## Kill switch

From your Mac, with `REDIS_URL` set to the Redis public URL:

```sh
go run ./cmd/killswitch on "pausing"
go run ./cmd/killswitch off
```
