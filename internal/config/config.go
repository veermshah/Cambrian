// Package config loads runtime configuration from environment variables.
//
// One Config is loaded at startup; later subsystems consume it via
// dependency injection rather than calling os.Getenv themselves.
package config

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is the typed view of every environment variable the swarm reads.
// NetworkMainnetReadOnly matches chain.NetworkMainnetReadOnly.
const NetworkMainnetReadOnly = "mainnet-readonly"

type Config struct {
	// Network selects which chain endpoints + behavior the system uses.
	// "devnet" uses test networks; "mainnet-readonly" reads mainnet at
	// real prices through clients that cannot send a transaction (agents
	// paper-trade); "mainnet" is still refused by the chain factories.
	Network string

	// DatabaseURL is the Supabase direct connection (port 5432). Used by
	// golang-migrate, which requires advisory locks + prepared statements
	// that pgBouncer in transaction mode does not support.
	DatabaseURL string

	// DatabasePoolURL is the Supabase pgBouncer pooled connection (port 6543).
	// Used by the app's pgx.Pool. Falls back to DatabaseURL when unset.
	DatabasePoolURL string

	// RedisURL is the Upstash TLS endpoint (rediss://...).
	RedisURL string

	AnthropicAPIKey       string
	OpenAIAPIKey          string
	HeliusDevnetURL       string
	AlchemyBaseSepoliaURL string
	// Mainnet RPCs for NETWORK=mainnet-readonly; public endpoints when unset.
	HeliusMainnetURL  string
	BaseMainnetRPCURL string
	// PublicFeed exposes an unauthenticated, read-only /public/live
	// summary for the showcase site (PUBLIC_FEED=1).
	PublicFeed bool
	// CORSOrigins allowed to read the API from a browser (CORS_ORIGINS,
	// comma separated).
	CORSOrigins      []string
	TelegramBotToken string
	TelegramChatID   string

	// MasterEncryptionKey is a 32-byte key encoded as 64 hex chars.
	// Wallet keys are encrypted at rest with AES-256-GCM under this key.
	MasterEncryptionKey string

	// MonthlyBudgetUSD caps total LLM + infra + RPC spend per calendar month.
	// Defaults to 100.
	MonthlyBudgetUSD float64

	// OrchestratorModel is the Claude model behind the epoch-level calls:
	// offspring quality checks, the bull/bear/synthesis review and
	// postmortems. Defaults to claude-opus-5-5. Agent strategists use the
	// model in their own genome, which evolution can change.
	OrchestratorModel string

	// LogLevel is one of debug | info | warn | error. Defaults to "info".
	LogLevel string

	// APIKey gates the dashboard API via the X-Api-Key header.
	APIKey string
}

// DefaultOrchestratorModel is the orchestrator's Claude model when
// ORCHESTRATOR_MODEL is unset.
const DefaultOrchestratorModel = "claude-opus-5-5"

// Load reads, validates, and returns the configuration. Returns an error
// naming any missing required variable or invalid value.
func Load() (*Config, error) {
	cfg := &Config{}

	required := map[string]*string{
		"NETWORK":               &cfg.Network,
		"DATABASE_URL":          &cfg.DatabaseURL,
		"REDIS_URL":             &cfg.RedisURL,
		"MASTER_ENCRYPTION_KEY": &cfg.MasterEncryptionKey,
		"API_KEY":               &cfg.APIKey,
	}
	for name, dest := range required {
		v := os.Getenv(name)
		if v == "" {
			return nil, fmt.Errorf("missing required environment variable %s", name)
		}
		*dest = v
	}

	switch cfg.Network {
	case "devnet", "mainnet", NetworkMainnetReadOnly:
		// ok
	default:
		return nil, fmt.Errorf("invalid NETWORK %q: must be devnet, %s or mainnet", cfg.Network, NetworkMainnetReadOnly)
	}

	key, err := normalizeMasterKey(cfg.MasterEncryptionKey)
	if err != nil {
		return nil, err
	}
	cfg.MasterEncryptionKey = key

	cfg.DatabasePoolURL = os.Getenv("DATABASE_POOL_URL")
	if cfg.DatabasePoolURL == "" {
		cfg.DatabasePoolURL = cfg.DatabaseURL
	}

	cfg.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	cfg.OpenAIAPIKey = os.Getenv("OPENAI_API_KEY")
	cfg.HeliusDevnetURL = os.Getenv("HELIUS_DEVNET_URL")
	cfg.AlchemyBaseSepoliaURL = os.Getenv("ALCHEMY_BASE_SEPOLIA_URL")
	cfg.HeliusMainnetURL = os.Getenv("HELIUS_MAINNET_URL")
	cfg.BaseMainnetRPCURL = os.Getenv("BASE_MAINNET_RPC_URL")
	cfg.PublicFeed = os.Getenv("PUBLIC_FEED") == "1" || os.Getenv("PUBLIC_FEED") == "true"
	for _, o := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}
	cfg.TelegramBotToken = os.Getenv("TELEGRAM_BOT_TOKEN")
	cfg.TelegramChatID = os.Getenv("TELEGRAM_CHAT_ID")

	cfg.OrchestratorModel = os.Getenv("ORCHESTRATOR_MODEL")
	if cfg.OrchestratorModel == "" {
		cfg.OrchestratorModel = DefaultOrchestratorModel
	}

	cfg.LogLevel = os.Getenv("LOG_LEVEL")
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}

	cfg.MonthlyBudgetUSD = 100
	if v := os.Getenv("MONTHLY_BUDGET_USD"); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("MONTHLY_BUDGET_USD %q: %w", v, err)
		}
		cfg.MonthlyBudgetUSD = parsed
	}

	return cfg, nil
}

// normalizeMasterKey accepts the 32-byte master key as 64 hex chars or
// as standard base64 (the form hosts like Render generate), and returns
// it as hex, which is what every consumer decodes.
func normalizeMasterKey(v string) (string, error) {
	if b, err := hex.DecodeString(v); err == nil && len(b) == 32 {
		return v, nil
	}
	if b, err := base64.StdEncoding.DecodeString(v); err == nil && len(b) == 32 {
		return hex.EncodeToString(b), nil
	}
	return "", fmt.Errorf("MASTER_ENCRYPTION_KEY must be 32 bytes as 64 hex chars or base64, got %d chars", len(v))
}
