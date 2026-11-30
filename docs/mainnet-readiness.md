# Mainnet readiness

Status of what a real-money run would need, as of this branch. Writable
mainnet is disabled in both chain factories; nothing here can move funds
until that line is changed on purpose.

## In place

- **Read-only mainnet mode.** `NETWORK=mainnet-readonly` reads mainnet
  through clients that refuse every write. A test checks that both
  factories only hand out read-only mainnet clients.
- **Kill switch.** `cmd/killswitch on|off|status` sets one Redis key. Every
  node checks the circuit breaker before each tick, and the safety guard
  keeps the breaker tripped while the key is set. If Redis can't be read,
  trading stops.
- **Global loss stop.** `MAX_TOTAL_LOSS_USD` turns the kill switch on when
  the swarm's total net P&L reaches the limit. It latches: only a person
  turns it off.
- **Trade audit log.** `TRADE_AUDIT_LOG` appends every trade, paper or real,
  to a JSON-lines file before it reaches Postgres.
- **Small treasury seed.** `seed.small.yaml.example`: three funded agents at
  $10 each on Solana, plus shadows.
- **Existing guards.** Strategists only return bounded config changes, never
  transactions. Every outbound transaction is simulated and checked against
  slippage limits and a per-chain destination allowlist before signing.
  Wallet keys are encrypted at rest.

## Not done yet

- **Real execution for three of the four strategies.** Momentum, liquidity
  provision and yield rotation record paper trades on every network today.
  Only liquidation hunting sends transactions. Wiring real swaps through
  Jupiter (with its slippage and priority-fee settings) is the main piece
  of work before real money means anything.
- **MEV protection.** Real Solana swaps should go through Jupiter's
  execution API or a Jito bundle rather than the public mempool.
- **A dedicated hot wallet.** Fund a fresh wallet with only the test
  amount, never a personal one.
- **A week of read-only mainnet first,** to see fills, failures and costs at
  real prices before any capital is at risk.

## What $30 of capital would show

Three agents at $10 each would make or lose cents per day: Solana fees are
small, but slippage and Jupiter fees take a real share of $10 trades. Its
value is proof that the swarm can sign and land real trades under hard
limits, not profit.
