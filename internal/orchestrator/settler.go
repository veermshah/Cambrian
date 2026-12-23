package orchestrator

import (
	"context"
	"time"
)

// RentPerDayUSD is what each agent pays for its share of the hosting,
// the same rent internal/sim charges. An agent that never trades still
// loses it, so doing nothing is not a way to live forever.
const RentPerDayUSD = 0.05

// EpochSettler is the optional store surface that closes every agent's
// books at the start of an epoch, before any life-or-death decision reads
// them. PostgresEpochStore implements it.
type EpochSettler interface {
	SettleEpoch(ctx context.Context, epochID string, now time.Time) ([]Ledger, error)
}
