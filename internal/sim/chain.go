package sim

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"

	"github.com/veermshah/cambrian/internal/chain"
)

// SimChain is a chain.ChainClient over the simulated market. One
// instance per chain is shared by every agent, so agents compete: a
// liquidatable loan can be taken once, by whoever reaches it first.
type SimChain struct {
	name   string
	native string
	market *Market
	rng    *rand.Rand

	mu     sync.Mutex
	cursor int
	loans  []*loan
	nextID int
	// gas charged per wallet address since the last DrainCosts call.
	gas map[string]float64
	seq int
}

type loan struct {
	id         string
	protocol   string
	asset      string // collateral asset
	collateral float64
	debtUSD    float64
	bonusBps   float64
	taken      bool
}

// liquidationThreshold is the loan-to-value at which a loan becomes
// liquidatable (health factor = collateral × LT / debt).
const liquidationThreshold = 0.80

// closeFactor is the share of a loan one liquidation may close, as on
// Aave and most lending markets.
const closeFactor = 0.5

// gasPerLiquidationUSD is charged for every liquidation attempt,
// successful or not. Losing a race still costs gas.
const gasPerLiquidationUSD = 0.40

// NewSimChain builds the shared client for "solana" or "base".
func NewSimChain(name string, market *Market, seed uint64) *SimChain {
	native := "SOL"
	if name == "base" {
		native = "ETH"
	}
	c := &SimChain{
		name:   name,
		native: native,
		market: market,
		rng:    rand.New(rand.NewPCG(seed, seed+uint64(len(name)))),
		gas:    map[string]float64{},
	}
	for i := 0; i < 30; i++ {
		c.originateLocked(0)
	}
	return c
}

// Advance moves the chain to market tick i and evolves the loan book:
// borrowers occasionally repay, and new loans are originated at healthy
// loan-to-values, more of them in bull regimes.
func (c *SimChain) Advance(i int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cursor = i
	// Drop repaid and taken loans.
	live := c.loans[:0]
	for _, l := range c.loans {
		if l.taken || c.rng.Float64() < 0.002 {
			continue
		}
		live = append(live, l)
	}
	c.loans = live
	rate := 0.25
	switch c.market.Ticks[i].Regime {
	case RegimeBull, RegimeRecovery:
		rate = 0.45
	case RegimeCrash:
		rate = 0.05
	}
	if len(c.loans) < 80 && c.rng.Float64() < rate {
		c.originateLocked(i)
	}
}

func (c *SimChain) originateLocked(i int) {
	protos := chainProtocols(c.name)
	price := c.market.Price(i, c.native)
	collateralUSD := 60 + c.rng.ExpFloat64()*240
	// Borrowers open between 50 % and 79 % LTV; the riskier ones fall
	// under the 80 % threshold after a modest drop.
	ltv := 0.50 + 0.29*c.rng.Float64()
	c.nextID++
	c.loans = append(c.loans, &loan{
		id:         fmt.Sprintf("%s-loan-%05d", c.name, c.nextID),
		protocol:   protos[c.rng.IntN(len(protos))],
		asset:      c.native,
		collateral: collateralUSD / price,
		debtUSD:    collateralUSD * ltv,
		bonusBps:   400 + float64(c.rng.IntN(5))*100,
	})
}

func chainProtocols(name string) []string {
	if name == "base" {
		return []string{"aave_v3", "morpho"}
	}
	return []string{"kamino", "marginfi"}
}

// DrainCosts returns and resets the gas each wallet spent.
func (c *SimChain) DrainCosts() map[string]float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.gas
	c.gas = map[string]float64{}
	return out
}

func (c *SimChain) ChainName() string   { return c.name }
func (c *SimChain) NativeToken() string { return c.native }

func (c *SimChain) GetBalance(context.Context, string) (float64, error)              { return 0, nil }
func (c *SimChain) GetTokenBalance(context.Context, string, string) (float64, error) { return 0, nil }

// GetQuote prices the volatile side of a stable/volatile pair. Tasks
// call GetQuote("USDC", "SOL", 1) and read Price as SOL in USD.
func (c *SimChain) GetQuote(_ context.Context, tokenIn, tokenOut string, amount float64) (*chain.Quote, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("sim: amount must be positive, got %v", amount)
	}
	asset := strings.ToUpper(tokenOut)
	if isStable(asset) {
		asset = strings.ToUpper(tokenIn)
	}
	if isStable(asset) {
		return nil, fmt.Errorf("sim: pair %s/%s has no volatile asset", tokenIn, tokenOut)
	}
	c.mu.Lock()
	i := c.cursor
	c.mu.Unlock()
	price := c.market.Price(i, asset)
	return &chain.Quote{
		Chain:       c.name,
		DEX:         "sim",
		TokenIn:     strings.ToUpper(tokenIn),
		TokenOut:    strings.ToUpper(tokenOut),
		AmountIn:    amount,
		AmountOut:   amount * price,
		Price:       price,
		GeneratedAt: c.market.Ticks[i].At,
	}, nil
}

func isStable(s string) bool { return s == "USDC" || s == "USDT" || s == "USDBC" || s == "USD" }

func (c *SimChain) ExecuteSwap(_ context.Context, q *chain.Quote, _ *chain.Wallet) (*chain.TxResult, error) {
	if q == nil {
		return nil, errors.New("sim: nil quote")
	}
	return &chain.TxResult{Signature: c.sig(), Success: true}, nil
}

func (c *SimChain) SimulateTransaction(context.Context, *chain.Transaction) (*chain.SimResult, error) {
	return &chain.SimResult{WouldSucceed: true}, nil
}

func (c *SimChain) SendTransaction(context.Context, *chain.Transaction, *chain.Wallet) (*chain.TxResult, error) {
	return &chain.TxResult{Signature: c.sig(), Success: true}, nil
}

func (c *SimChain) sig() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	return fmt.Sprintf("sim-%s-%07d", c.name, c.seq)
}

// GetLendingPositions lists open loans on a protocol with their current
// health factor, lowest first.
func (c *SimChain) GetLendingPositions(_ context.Context, protocol string) ([]chain.LendingPosition, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	price := c.market.Price(c.cursor, c.native)
	var out []chain.LendingPosition
	for _, l := range c.loans {
		if l.taken || l.protocol != protocol {
			continue
		}
		collateralUSD := l.collateral * price
		// A liquidator may seize at most closeFactor of the collateral,
		// and earns the bonus on that slice only.
		out = append(out, chain.LendingPosition{
			Chain:            c.name,
			Protocol:         l.protocol,
			Owner:            l.id,
			CollateralAsset:  l.asset,
			CollateralAmt:    math.Round(collateralUSD*closeFactor*100) / 100,
			DebtAsset:        "USDC",
			DebtAmt:          l.debtUSD,
			HealthFactor:     collateralUSD * liquidationThreshold / l.debtUSD,
			LiquidationBonus: l.bonusBps,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].HealthFactor < out[j].HealthFactor })
	return out, nil
}

// GetYieldRates returns the market APY for each requested protocol that
// lives on this chain.
func (c *SimChain) GetYieldRates(_ context.Context, protos []string) ([]chain.YieldRate, error) {
	c.mu.Lock()
	t := c.market.Ticks[c.cursor]
	c.mu.Unlock()
	local := map[string]bool{}
	for _, p := range chainProtocols(c.name) {
		local[p] = true
	}
	var out []chain.YieldRate
	for _, p := range protos {
		if !local[p] {
			continue
		}
		out = append(out, chain.YieldRate{
			Chain: c.name, Protocol: p, Asset: "USDC",
			APY: t.APY[p], TVL: 5e7, UpdatedAt: t.At,
		})
	}
	return out, nil
}

// ExecuteLiquidation succeeds only if the loan is still open and still
// under water. Every attempt pays gas.
func (c *SimChain) ExecuteLiquidation(_ context.Context, pos *chain.LendingPosition, w *chain.Wallet) (*chain.TxResult, error) {
	if pos == nil || w == nil {
		return nil, errors.New("sim: nil position or wallet")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gas[w.Address] += gasPerLiquidationUSD
	c.seq++
	sig := fmt.Sprintf("sim-%s-%07d", c.name, c.seq)
	price := c.market.Price(c.cursor, c.native)
	for _, l := range c.loans {
		if l.id != pos.Owner {
			continue
		}
		if l.taken {
			return &chain.TxResult{Signature: sig, Success: false, ErrorMsg: "already liquidated"}, nil
		}
		if l.collateral*price*liquidationThreshold/l.debtUSD >= 1 {
			return &chain.TxResult{Signature: sig, Success: false, ErrorMsg: "position healthy"}, nil
		}
		l.taken = true
		return &chain.TxResult{Signature: sig, Success: true, FeePaidUSD: gasPerLiquidationUSD}, nil
	}
	return &chain.TxResult{Signature: sig, Success: false, ErrorMsg: "unknown position"}, nil
}

var _ chain.ChainClient = (*SimChain)(nil)
