package chain

import (
	"context"
	"errors"
	"testing"
)

func TestReadOnlyRefusesEveryWrite(t *testing.T) {
	fake := NewFake("solana", "SOL")
	ro := ReadOnly(fake)
	if !IsReadOnly(ro) || IsReadOnly(fake) {
		t.Fatal("IsReadOnly misreports")
	}
	ctx := context.Background()
	w := &Wallet{Chain: "solana", Address: "w"}
	if _, err := ro.ExecuteSwap(ctx, &Quote{}, w); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("ExecuteSwap: %v", err)
	}
	if _, err := ro.SendTransaction(ctx, &Transaction{}, w); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("SendTransaction: %v", err)
	}
	if _, err := ro.ExecuteLiquidation(ctx, &LendingPosition{}, w); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("ExecuteLiquidation: %v", err)
	}
	if ro.ChainName() != "solana" {
		t.Fatal("reads should pass through")
	}
}

func TestMainnetFactoriesAreReadOnly(t *testing.T) {
	for _, name := range []string{"solana", "base"} {
		f, err := Get(name)
		if err != nil {
			t.Fatal(err)
		}
		c, err := f(Config{Network: NetworkMainnetReadOnly})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !IsReadOnly(c) {
			t.Fatalf("%s mainnet client must be read-only", name)
		}
		if _, err := f(Config{Network: "mainnet"}); err == nil {
			t.Fatalf("%s: writable mainnet must stay disabled", name)
		}
	}
}

type lendingStub struct{ ChainClient }

func (lendingStub) GetLendingPositions(context.Context, string) ([]LendingPosition, error) {
	return []LendingPosition{{Protocol: "marginfi"}}, nil
}

func TestReadOnlyLendingScanOff(t *testing.T) {
	on := readOnlyFor(lendingStub{}, nil)
	if got, _ := on.GetLendingPositions(context.Background(), "marginfi"); len(got) != 1 {
		t.Fatalf("scan on: got %d positions, want 1", len(got))
	}
	off := readOnlyFor(lendingStub{}, map[string]string{"lending_scan": "off"})
	if got, err := off.GetLendingPositions(context.Background(), "marginfi"); err != nil || len(got) != 0 {
		t.Fatalf("scan off: got %v, %v", got, err)
	}
	if !IsReadOnly(off) {
		t.Fatal("scan-off client must still be read-only")
	}
}
