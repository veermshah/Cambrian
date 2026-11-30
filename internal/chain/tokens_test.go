package chain

import "testing"

func TestResolveTokens(t *testing.T) {
	if got := resolveSolanaToken("usdc"); got != "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v" {
		t.Fatalf("solana USDC = %s", got)
	}
	if got := resolveSolanaToken(wrappedSOLMint); got != wrappedSOLMint {
		t.Fatalf("mint should pass through, got %s", got)
	}
	addr, dec, ok := resolveBaseToken("USDC")
	if !ok || dec != 6 || addr != "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913" {
		t.Fatalf("base USDC = %s %d %v", addr, dec, ok)
	}
	if _, _, ok := resolveBaseToken("0x0000000000000000000000000000000000000001"); ok {
		t.Fatal("raw address should not resolve as a symbol")
	}
}
