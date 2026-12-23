package llm

import (
	"errors"
	"testing"
	"time"
)

func TestTrackMonthlySpend(t *testing.T) {
	t.Cleanup(func() { TrackMonthlySpend(DefaultSpendCapUSD, 0, nil) })
	saved := 0.0
	TrackMonthlySpend(1, 0.9, func(_ time.Time, usd float64) { saved += usd })
	if err := spendGuard.check(); err != nil {
		t.Fatalf("under the cap: %v", err)
	}
	spendGuard.add(0.2)
	if saved != 0.2 {
		t.Errorf("persisted %v, want 0.2", saved)
	}
	if err := spendGuard.check(); !errors.Is(err, ErrSpendCap) {
		t.Errorf("spend from before the restart must count: %v", err)
	}
	spendGuard.now = func() time.Time { return time.Now().AddDate(0, 0, 40) }
	if err := spendGuard.check(); err != nil {
		t.Errorf("a new month starts from zero: %v", err)
	}
}
