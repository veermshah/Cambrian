package tasks

import (
	"context"

	"github.com/veermshah/cambrian/internal/chain"
)

type walletsKey struct{}

// WithWallets attaches one agent's wallets to the context passed to
// Build. Task deps are registered once per process (Set*Deps), but each
// agent signs with its own wallet, so the factory overrides the shared
// deps' Wallets with these when present.
func WithWallets(ctx context.Context, w map[string]*chain.Wallet) context.Context {
	return context.WithValue(ctx, walletsKey{}, w)
}

func walletsFrom(ctx context.Context) map[string]*chain.Wallet {
	if ctx == nil {
		return nil
	}
	w, _ := ctx.Value(walletsKey{}).(map[string]*chain.Wallet)
	return w
}

// CapitalSeeder is implemented by every built-in task: the runtime seeds
// an agent's starting capital after Build.
type CapitalSeeder interface {
	SeedFreeCapital(usd float64)
}
