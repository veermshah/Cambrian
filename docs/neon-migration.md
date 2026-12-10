# Moving cambrian-db from Render to Neon

Render's free Postgres `cambrian-db` (created Nov 29, 2026) is suspended on
Dec 29, 2026 and deleted after a grace period. This moves the database to a
Neon Free project. The swarm stays on Render.

## What's in the database

Paper-trading state for the read-only mainnet swarm: agents and their
lineage, epochs, paper trades, ledgers, strategist decisions, postmortems,
price history and intel logs (`internal/db/migrations`). No real funds.
`cmd/start` migrates, creates treasury rows and re-seeds an empty database,
so a fresh database works with no manual steps. Copying the data only keeps
the history shown on the Live page since Nov 29.

## Neon project

- Account: the Neon account on veermickey@gmail.com (not the ACM org).
- Project `cambrian`, Postgres 16, region AWS US West 2 (Oregon, next to
  the Render service).
- Compute: min and max 0.25 CU. Scale to zero stays on (Free plan).
- Free plan: 100 CU-hours a month per project and 1 GB storage. At 0.25 CU
  that is about 400 awake hours a month, roughly 13 hours a day. The
  database only wakes while the Render service runs, so keep
  `.github/workflows/keep-awake.yml` at 12 hours a day (8 AM to 8 PM
  Central; this branch sets that). When the
  allowance runs out Neon suspends the compute until the next month; data
  is kept.

## Steps

1. Create the Neon project and copy its direct connection string
   (Dashboard > Connect, "Connection pooling" off). It ends in
   `?sslmode=require`.
2. Optional, to keep history: copy the data. In the Render dashboard, add
   your own IP to cambrian-db's Networking allowlist, copy its External
   Database URL, then on your Mac:

   ```sh
   pg_dump --no-owner --no-acl -Fc "$RENDER_EXTERNAL_URL" -f cambrian.dump
   pg_restore --no-owner --no-acl -d "$NEON_DIRECT_URL" cambrian.dump
   ```

   Use pg_dump 16 or newer. Remove the allowlist entry afterwards.
   Keep `MASTER_ENCRYPTION_KEY` unchanged on the service: the paper
   wallets' keys in `agents` are encrypted with it.
3. On the Render service `cambrian`, set `DATABASE_URL` to the Neon direct
   URL. Saving redeploys; `cmd/start` runs migrations (a no-op on restored
   data, a fresh schema and seed otherwise).
4. Check `https://cambrian.onrender.com/healthz` and the site's Live page.
5. Merge this branch so `render.yaml` no longer declares `cambrian-db` and
   points at `main`, then resume blueprint sync.
6. After Dec 29 Render removes cambrian-db by itself; nothing to delete.

## Rollback

Until Dec 29, set `DATABASE_URL` back to cambrian-db's internal URL.
