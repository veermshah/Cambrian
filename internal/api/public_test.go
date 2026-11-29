package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPublicFeedOffByDefault(t *testing.T) {
	srv, _ := newTestServer(t, true)
	if rec := do(t, srv, http.MethodGet, "/public/live", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("want 404 when PublicFeed is off, got %d", rec.Code)
	}
}

func TestPublicFeedNeedsNoKeyAndLeaksNothing(t *testing.T) {
	store := seedStore(t)
	srv, err := NewServer(ServerConfig{Store: store, APIKey: "test-key", AuthRequired: true, PublicFeed: true, Network: "mainnet-readonly"})
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, srv, http.MethodGet, "/public/live", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("public feed should allow any origin")
	}
	var got PublicLive
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.PaperOnly || got.Network != "mainnet-readonly" {
		t.Fatalf("mode fields wrong: %+v", got)
	}
	if got.Totals.Agents != len(store.Agents) {
		t.Fatalf("agents %d, want %d", got.Totals.Agents, len(store.Agents))
	}
	body := strings.ToLower(rec.Body.String())
	for _, banned := range []string{"wallet", "key", "prompt", "strategy_config"} {
		if strings.Contains(body, banned) {
			t.Fatalf("public feed must not mention %q", banned)
		}
	}
	// The rest of the API still needs the key.
	if rec := do(t, srv, http.MethodGet, "/api/agents", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/agents without key: %d", rec.Code)
	}
}
