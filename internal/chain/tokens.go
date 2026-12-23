package chain

import "strings"

const (
	wrappedSOLMint = "So11111111111111111111111111111111111111112"

	// Native ETH sentinel address used by 1inch + Paraswap.
	nativeETHAddress = "0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
)

// Tasks speak in symbols ("USDC", "SOL"); chain clients need mints and
// contract addresses. These tables resolve the symbols the tasks use.
//
// Prices come from mainnet routes on both chains. Jupiter only quotes
// mainnet, and 1inch does not deploy on testnets, so a devnet or Sepolia
// node paper-trades at real mainnet prices. That is what a shadow node
// wants: real prices, no real money.
var solanaMints = map[string]string{
	"SOL":  wrappedSOLMint,
	"WSOL": wrappedSOLMint,
	"USDC": "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v",
	"USDT": "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB",
}

var baseMainnetTokens = map[string]string{
	"ETH":  nativeETHAddress,
	"WETH": "0x4200000000000000000000000000000000000006",
	"USDC": "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913",
	// 6-decimal bridged USDC, still widely pooled on Base.
	"USDBC": "0xd9aAEc86B65D86f6A7B5B1b0c42FFA531710b6CA",
}

var baseDecimals = map[string]uint8{
	"ETH": 18, "WETH": 18, "USDC": 6, "USDBC": 6,
}

// resolveSolanaToken maps a symbol to its mint, or returns the input
// unchanged when it is already a mint.
func resolveSolanaToken(token string) string {
	if m, ok := solanaMints[strings.ToUpper(token)]; ok {
		return m
	}
	return token
}

// resolveBaseToken maps a symbol to its mainnet address and known
// decimals; ok is false when token is not a known symbol.
func resolveBaseToken(token string) (addr string, decimals uint8, ok bool) {
	sym := strings.ToUpper(token)
	a, ok := baseMainnetTokens[sym]
	if !ok {
		return token, 0, false
	}
	return a, baseDecimals[sym], true
}

// SymbolFor maps a mint or contract address in the tables above back to
// its symbol, and returns anything else unchanged.
func SymbolFor(token string) string {
	for sym, addr := range baseMainnetTokens {
		if strings.EqualFold(addr, token) {
			return sym
		}
	}
	for sym, mint := range solanaMints {
		if mint == token {
			if sym == "WSOL" {
				return "SOL"
			}
			return sym
		}
	}
	return token
}
