package chain

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestYieldClientFetchMarginFi(t *testing.T) {
	// Shape of Project 0's /v0/bankMetrics: numbers are strings, APYs are
	// fractions, and non-p0 scopes wrap other protocols.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{
			"banks":[
				{"symbol":"USDC","scope":"p0","priced":true,"depositApy":"0.0614","totalDepositsUsd":"6851187.5"},
				{"symbol":"USDC","scope":"p0","priced":true,"depositApy":"0.0300","totalDepositsUsd":"900000"},
				{"symbol":"SOL","scope":"kamino","priced":true,"depositApy":"0.0336","totalDepositsUsd":"39078.4"},
				{"symbol":"cgntSOL","scope":"p0","priced":true,"depositApy":"0.7577","totalDepositsUsd":"5.5"},
				{"symbol":"mSOL","scope":"p0","priced":false,"depositApy":"0.0013","totalDepositsUsd":"3304472.2"},
				{"symbol":"JitoSOL","scope":"p0","priced":true,"depositApy":"0.0012","totalDepositsUsd":"250000"}
			]
		}`)
	}))
	defer srv.Close()

	y := newYieldClient(map[string]string{"marginfi_yield_url": srv.URL})
	got, err := y.fetch(context.Background(), []string{"marginfi"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %+v, want USDC and JitoSOL only", got)
	}
	if got[0].Protocol != "marginfi" || got[0].Asset != "USDC" || got[0].APY != 0.0614 {
		t.Errorf("USDC row wrong: %+v", got[0])
	}
}

func TestYieldClientFetchKamino(t *testing.T) {
	// Shape of Kamino's /kamino-market/{market}/reserves/metrics.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[
			{"reserve":"r1","liquidityToken":"JitoSOL","supplyApy":"0.075","totalSupplyUsd":"50000000"},
			{"reserve":"r2","liquidityToken":"USDC","supplyApy":"0.041","totalSupplyUsd":"80000000"},
			{"reserve":"r3","liquidityToken":"USDC","supplyApy":"0.108","totalSupplyUsd":"2000000"},
			{"reserve":"r4","liquidityToken":"USDC","supplyApy":"0","totalSupplyUsd":"0"},
			{"reserve":"r5","liquidityToken":"SOL","supplyApy":"0.035","totalSupplyUsd":"20000000"}
		]`)
	}))
	defer srv.Close()

	y := newYieldClient(map[string]string{"kamino_yield_url": srv.URL})
	got, err := y.fetch(context.Background(), []string{"kamino"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("rates = %+v, want 3 (one per token)", got)
	}
	if got[1].Asset != "USDC" || got[1].APY != 0.108 {
		t.Errorf("USDC should keep the best reserve: %+v", got[1])
	}
	if got[2].Asset != "SOL" || got[2].Protocol != "kamino" {
		t.Errorf("third row wrong: %+v", got[2])
	}
}

func TestYieldClientUnknownProtocolSilentlyDropped(t *testing.T) {
	y := newYieldClient(nil)
	got, err := y.fetch(context.Background(), []string{"aave"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v, want empty for non-Solana protocol", got)
	}
}

func TestYieldClientHTTP500Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `down`)
	}))
	defer srv.Close()
	y := newYieldClient(map[string]string{"marginfi_yield_url": srv.URL})
	_, err := y.fetch(context.Background(), []string{"marginfi"})
	if err == nil {
		t.Fatal("expected error")
	}
}
