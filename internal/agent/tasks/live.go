package tasks

import (
	"context"
	"strings"

	"github.com/veermshah/cambrian/internal/chain"
)

// Live yield sanity limits. Agents hold dollars, so they only lend
// stablecoins, and only into markets big and boring enough to be real: a
// dust market quoting 168% is an oracle artifact, not income.
const (
	minLiveYieldTVLUSD = 1_000_000
	maxLiveYieldAPY    = 0.40
)

var stableSymbols = map[string]bool{
	"USDC": true, "USDT": true, "USDBC": true, "USD": true, "USDS": true, "PYUSD": true,
}

// LiveClients adapts real chain clients to what the tasks expect. The
// simulator's clients already behave this way.
//
//   - Quotes: tasks ask for GetQuote("USDC", "SOL") and read Price as the
//     dollar price of SOL. Real aggregators answer with SOL per USDC, the
//     inverse, which made momentum agents buy when the asset fell.
//   - Yields: stablecoin markets only, with a size floor and a rate cap,
//     and one protocol being down does not hide the others.
func LiveClients(in map[string]chain.ChainClient) map[string]chain.ChainClient {
	out := make(map[string]chain.ChainClient, len(in))
	for name, c := range in {
		out[name] = liveClient{ChainClient: c}
	}
	return out
}

type liveClient struct{ chain.ChainClient }

func (c liveClient) GetQuote(ctx context.Context, tokenIn, tokenOut string, amount float64) (*chain.Quote, error) {
	q, err := c.ChainClient.GetQuote(ctx, tokenIn, tokenOut, amount)
	if err != nil || q == nil {
		return q, err
	}
	if !stableSymbols[strings.ToUpper(tokenIn)] || stableSymbols[strings.ToUpper(tokenOut)] {
		return q, nil
	}
	price := q.Price
	if price <= 0 && q.AmountIn > 0 {
		price = q.AmountOut / q.AmountIn
	}
	if price <= 0 {
		return q, nil
	}
	cp := *q
	cp.Price = 1 / price
	return &cp, nil
}

func (c liveClient) GetYieldRates(ctx context.Context, protocols []string) ([]chain.YieldRate, error) {
	var (
		out     []chain.YieldRate
		lastErr error
		ok      bool
	)
	for _, p := range protocols {
		rates, err := c.ChainClient.GetYieldRates(ctx, []string{p})
		if err != nil {
			lastErr = err
			continue
		}
		ok = true
		for _, r := range rates {
			if !stableSymbols[strings.ToUpper(chain.SymbolFor(r.Asset))] {
				continue
			}
			if r.TVL < minLiveYieldTVLUSD || r.APY <= 0 || r.APY > maxLiveYieldAPY {
				continue
			}
			r.Asset = strings.ToUpper(chain.SymbolFor(r.Asset))
			out = append(out, r)
		}
	}
	if !ok {
		return nil, lastErr
	}
	return out, nil
}
