# Host a live read-only swarm on mainnet

`NETWORK=mainnet-readonly` runs the real swarm against Solana and Base
mainnet: real prices, real lending books, real yields. The chain clients it
builds cannot send a transaction (`chain.ReadOnly`), so every trade is a
paper trade. Paper liquidations book a tenth of the bonus, because real
liquidations mostly go to faster bots.

## Cost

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

## Steps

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
   EPOCH_INTERVAL=1h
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
