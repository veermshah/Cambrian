//go:build !js

package chain

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// MarginFi (now run by Project 0) and Kamino each publish a JSON API
// with current bank / reserve rates. We read those rather than scanning
// reserve accounts on chain: the strategist only needs APY snapshots.
// Both return APYs as fractions (0.05 is 5%) and numbers as strings.
//
// URLs default to the public mainnet endpoints; tests and devnet
// integrations override via chain.Config.Extra: the keys
// "marginfi_yield_url" and "kamino_yield_url".

const (
	// Project 0's public bank metrics (marginfi banks have scope "p0").
	defaultMarginFiYieldURL = "https://api.0.xyz/v0/bankMetrics"
	// Kamino's primary lending market.
	defaultKaminoYieldURL = "https://api.kamino.finance/kamino-market/7u3HeHxYDLhnCoErrtycNokbQYbWGzLs6JSDqGAv5PfF/reserves/metrics?env=mainnet-beta"
	yieldHTTPTimeout      = 10 * time.Second
	// Pools below this size quote noisy APYs (a $5 bank at 75%), so the
	// strategist never sees them.
	minYieldTVLUSD = 10_000
)

type yieldClient struct {
	http        *http.Client
	marginFiURL string
	kaminoURL   string
}

func newYieldClient(extra map[string]string) *yieldClient {
	mf := defaultMarginFiYieldURL
	if v, ok := extra["marginfi_yield_url"]; ok && v != "" {
		mf = v
	}
	kam := defaultKaminoYieldURL
	if v, ok := extra["kamino_yield_url"]; ok && v != "" {
		kam = v
	}
	return &yieldClient{
		http:        &http.Client{Timeout: yieldHTTPTimeout},
		marginFiURL: mf,
		kaminoURL:   kam,
	}
}

// fetch returns YieldRate rows for whichever subset of {marginfi, kamino}
// the caller requested. Unknown protocols are silently skipped: they
// land elsewhere in the swarm via the Base client (Aave, Morpho).
func (y *yieldClient) fetch(ctx context.Context, protocols []string) ([]YieldRate, error) {
	out := make([]YieldRate, 0)
	for _, p := range protocols {
		switch strings.ToLower(p) {
		case "marginfi":
			rates, err := y.fetchMarginFi(ctx)
			if err != nil {
				return nil, err
			}
			out = append(out, rates...)
		case "kamino":
			rates, err := y.fetchKamino(ctx)
			if err != nil {
				return nil, err
			}
			out = append(out, rates...)
		}
	}
	return out, nil
}

type marginFiBankResp struct {
	Banks []struct {
		Symbol           string      `json:"symbol"`
		Scope            string      `json:"scope"`
		Priced           bool        `json:"priced"`
		DepositAPY       json.Number `json:"depositApy"`
		TotalDepositsUSD json.Number `json:"totalDepositsUsd"`
	} `json:"banks"`
}

func (y *yieldClient) fetchMarginFi(ctx context.Context) ([]YieldRate, error) {
	body, err := y.do(ctx, y.marginFiURL)
	if err != nil {
		return nil, fmt.Errorf("marginfi yield: %w", err)
	}
	var parsed marginFiBankResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("marginfi yield: decode: %w", err)
	}
	best := newBestRates("marginfi")
	for _, b := range parsed.Banks {
		// Other scopes (kamino, juplend) are Project 0 wrappers around
		// other protocols' reserves, not marginfi banks.
		if !b.Priced || (b.Scope != "" && b.Scope != "p0") {
			continue
		}
		best.add(b.Symbol, num(b.DepositAPY), num(b.TotalDepositsUSD))
	}
	return best.rates(), nil
}

type kaminoReserve struct {
	LiquidityToken string      `json:"liquidityToken"`
	SupplyAPY      json.Number `json:"supplyApy"`
	TotalSupplyUSD json.Number `json:"totalSupplyUsd"`
}

func (y *yieldClient) fetchKamino(ctx context.Context) ([]YieldRate, error) {
	body, err := y.do(ctx, y.kaminoURL)
	if err != nil {
		return nil, fmt.Errorf("kamino yield: %w", err)
	}
	var parsed []kaminoReserve
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("kamino yield: decode: %w", err)
	}
	best := newBestRates("kamino")
	for _, r := range parsed {
		best.add(r.LiquidityToken, num(r.SupplyAPY), num(r.TotalSupplyUSD))
	}
	return best.rates(), nil
}

// bestRates keeps one row per asset: the highest-APY pool that clears
// minYieldTVLUSD. Both protocols list several pools per token.
type bestRates struct {
	protocol string
	order    []string
	by       map[string]YieldRate
	now      time.Time
}

func newBestRates(protocol string) *bestRates {
	return &bestRates{protocol: protocol, by: map[string]YieldRate{}, now: time.Now().UTC()}
}

func (b *bestRates) add(symbol string, apy, tvl float64) {
	if symbol == "" || tvl < minYieldTVLUSD {
		return
	}
	cur, ok := b.by[symbol]
	if ok && cur.APY >= apy {
		return
	}
	if !ok {
		b.order = append(b.order, symbol)
	}
	b.by[symbol] = YieldRate{Chain: "solana", Protocol: b.protocol, Asset: symbol, APY: apy, TVL: tvl, UpdatedAt: b.now}
}

func (b *bestRates) rates() []YieldRate {
	out := make([]YieldRate, 0, len(b.order))
	for _, s := range b.order {
		out = append(out, b.by[s])
	}
	return out
}

// num parses a JSON number that may arrive quoted; bad values read as 0.
func num(n json.Number) float64 {
	f, err := strconv.ParseFloat(strings.Trim(string(n), `"`), 64)
	if err != nil {
		return 0
	}
	return f
}

func (y *yieldClient) do(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := y.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, truncate(string(body), 256))
	}
	return body, nil
}
