package chain

import (
	"context"
	"errors"
)

// ErrReadOnly is returned by every write on a read-only client. Tasks
// that see it record a paper trade instead.
var ErrReadOnly = errors.New("chain: read-only mode, no transaction sent")

// ReadOnly wraps a client so it can read mainnet (balances, quotes,
// lending positions, yields) but can never send a transaction. It is the
// only way the factories hand out a mainnet client, which makes the
// read-only guarantee structural rather than a flag each task must check.
func ReadOnly(c ChainClient) ChainClient { return readOnly{ChainClient: c} }

// readOnlyFor applies the read-only wrapper with the options a factory's
// Extra map carries. lending_scan=off skips GetLendingPositions: on
// mainnet it pages every lending account of a protocol over
// getProgramAccounts, which needs far more memory than a free host's
// 512 MB and gets the process OOM-killed.
func readOnlyFor(c ChainClient, extra map[string]string) ChainClient {
	return readOnly{ChainClient: c, noLendingScan: extra["lending_scan"] == "off"}
}

// IsReadOnly reports whether c refuses writes.
func IsReadOnly(c ChainClient) bool {
	_, ok := c.(readOnly)
	return ok
}

type readOnly struct {
	ChainClient
	noLendingScan bool
}

func (r readOnly) GetLendingPositions(ctx context.Context, protocol string) ([]LendingPosition, error) {
	if r.noLendingScan {
		return nil, nil
	}
	return r.ChainClient.GetLendingPositions(ctx, protocol)
}

func (readOnly) ExecuteSwap(context.Context, *Quote, *Wallet) (*TxResult, error) {
	return nil, ErrReadOnly
}

func (readOnly) SendTransaction(context.Context, *Transaction, *Wallet) (*TxResult, error) {
	return nil, ErrReadOnly
}

func (readOnly) ExecuteLiquidation(context.Context, *LendingPosition, *Wallet) (*TxResult, error) {
	return nil, ErrReadOnly
}
