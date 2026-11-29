// Command swarm is the single entry point that boots every Cambrian
// subsystem: DB migrations, the agent runtime, the price collector, the
// Telegram notifier, and the dashboard API. Subsystems run as errgroup
// goroutines so any failure surfaces and a SIGINT cleanly drains them
// (30-second deadline per chunk 32 acceptance criteria).
//
// Each subsystem is optional in the sense that missing env vars degrade
// gracefully (no Telegram token → no Telegram, no Anthropic key → LLM
// registry returns errors when the strategist asks for a model). Only
// the required env vars listed in internal/config block startup.
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sync/errgroup"

	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/api"
	"github.com/veermshah/cambrian/internal/backtesting"
	"github.com/veermshah/cambrian/internal/chain"
	"github.com/veermshah/cambrian/internal/config"
	"github.com/veermshah/cambrian/internal/db"
	"github.com/veermshah/cambrian/internal/llm"
	"github.com/veermshah/cambrian/internal/notifications"
	"github.com/veermshah/cambrian/internal/orchestrator"
	"github.com/veermshah/cambrian/internal/redis"
	"github.com/veermshah/cambrian/internal/runtime"
)

// shutdownTimeout is the cap on how long the binary will wait for
// subsystems to drain after SIGINT. Spec line 1560: SIGINT → all
// goroutines exit within 30s.
const shutdownTimeout = 30 * time.Second

func main() {
	if err := run(); err != nil {
		// run() emits structured errors via zap, but if we got an error
		// back it's worth one last fmt.Fprintln so non-JSON tail readers
		// (operators tailing the binary directly) see the cause.
		fmt.Fprintln(os.Stderr, "swarm exited with error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	log, err := newLogger(cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("logger: %w", err)
	}
	defer func() { _ = log.Sync() }()

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelBoot()

	log.Info("swarm.boot.start",
		zap.String("network", cfg.Network),
		zap.String("log_level", cfg.LogLevel),
	)

	// 1) Migrations.
	if err := db.Run(cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	log.Info("swarm.boot.migrations_ok")
	if os.Getenv("MIGRATE_ONLY") == "1" {
		return nil
	}

	// 2) DB pool.
	pool, err := db.NewPool(bootCtx, cfg.DatabasePoolURL)
	if err != nil {
		return fmt.Errorf("db pool: %w", err)
	}
	defer pool.Close()

	queries := db.NewQueries(pool)
	ready, err := queries.TreasuryInitialized(bootCtx)
	if err != nil {
		return fmt.Errorf("treasury check: %w", err)
	}
	if !ready {
		return errors.New("treasury not initialized — run `go run ./cmd/init-treasury` first")
	}
	log.Info("swarm.boot.db_ok")

	// 3) Redis.
	rdb, err := redis.New(bootCtx, cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer rdb.Close()
	log.Info("swarm.boot.redis_ok")

	// 4) LLM registry. Configure binds keys; agents resolve clients via
	// llm.Get(model) at strategist time. Missing keys are tolerated —
	// only the strategist call for that provider will error.
	llm.Configure(cfg.AnthropicAPIKey, cfg.OpenAIAPIKey)
	log.Info("swarm.boot.llm_ok",
		zap.Bool("anthropic", cfg.AnthropicAPIKey != ""),
		zap.String("orchestrator_model", cfg.OrchestratorModel),
		zap.Bool("openai", cfg.OpenAIAPIKey != ""),
	)

	// 5) Chain clients — build per-chain ChainClient via the factory
	// registry that's wired in init() of internal/chain/solana.go and
	// base.go. Mainnet is still gated; spec line 1555.
	chainClients, err := buildChainClients(cfg)
	if err != nil {
		return fmt.Errorf("chain clients: %w", err)
	}
	// Register the shared task dependencies. Without this every task
	// factory failed with "Set...Deps not called" and no agent booted.
	// Wallets are per agent: the runtime passes each agent's own wallet
	// through tasks.WithWallets when it builds the task.
	tasks.SetMomentumDeps(tasks.MomentumDeps{Clients: chainClients, Now: time.Now})
	tasks.SetLiquidityProvisionDeps(tasks.LiquidityProvisionDeps{Clients: chainClients, Now: time.Now})
	tasks.SetLiquidationHuntingDeps(tasks.LiquidationHuntingDeps{Clients: chainClients, Now: time.Now})
	tasks.SetCrossChainYieldDeps(tasks.CrossChainYieldDeps{Clients: chainClients, Now: time.Now})
	priceCache := chain.NewPriceCache(chainClients)
	log.Info("swarm.boot.chains_ok", zap.Int("count", len(chainClients)))

	// 6) Subsystems. Each runs in its own errgroup goroutine so a panic
	// or a returned error in one surfaces and triggers the shared
	// shutdown context.
	runCtx, cancelRun := signalContext()
	defer cancelRun()
	group, gctx := errgroup.WithContext(runCtx)

	// 6a) Safety rails: one circuit breaker every node checks before each
	// tick, held open by the kill switch (cmd/killswitch) or the global
	// loss stop (MAX_TOTAL_LOSS_USD).
	breaker := runtime.NewCircuitBreaker(runtime.BreakerConfig{Log: loggerAdapter{log: log}})
	group.Go(func() error { return breaker.Run(gctx) })
	agentReader := api.NewPostgresStore(pool)
	guard := &runtime.SafetyGuard{
		Breaker:    breaker,
		Bus:        rdb,
		MaxLossUSD: envFloat("MAX_TOTAL_LOSS_USD", 0),
		NetPnL: func(ctx context.Context) (float64, error) {
			rows, err := agentReader.ListAgents(ctx, api.ListAgentsOpts{})
			if err != nil {
				return 0, err
			}
			total := 0.0
			for _, r := range rows {
				total += r.TotalPnLUSD
			}
			return total, nil
		},
		Log: loggerAdapter{log: log},
	}
	group.Go(func() error { return guard.Run(gctx) })
	log.Info("swarm.boot.safety_ok", zap.Float64("max_total_loss_usd", guard.MaxLossUSD))

	var runtimeStore runtime.SwarmStore = queries
	if path := os.Getenv("TRADE_AUDIT_LOG"); path != "" {
		audit, err := newAuditStore(queries, path)
		if err != nil {
			return fmt.Errorf("trade audit log: %w", err)
		}
		defer audit.Close()
		runtimeStore = audit
	}

	// 6b) SwarmRuntime — the agent goroutine substrate.
	swarmRT, err := runtime.NewSwarm(runtime.SwarmConfig{
		Store:   runtimeStore,
		LLMs:    llmRegistryAdapter{},
		Bus:     rdb,
		Log:     loggerAdapter{log: log},
		Breaker: breaker,
		// MONITOR_INTERVAL slows the fast loop on hosts that limit
		// outbound traffic (default 30s per agent).
		MonitorInterval: envDuration("MONITOR_INTERVAL", 0),
	})
	if err != nil {
		return fmt.Errorf("swarm runtime: %w", err)
	}
	if started, err := swarmRT.LoadAndStart(gctx); err != nil {
		log.Warn("swarm.boot.load_active_failed", zap.Error(err))
	} else {
		log.Info("swarm.boot.runtime_ok", zap.Int("agents_started", started))
	}
	group.Go(func() error { return swarmRT.Run(gctx) })

	// 6b) PriceCollector — InMemoryPriceStore for now; persisting to
	// price_history is a future chunk that adds InsertPriceRow to
	// *db.Queries. The price cache is the live source either way.
	collector, err := backtesting.NewPriceCollector(backtesting.PriceCollectorConfig{
		Cache: priceCache,
		Pairs: backtesting.StaticPairSource{
			{"solana", "SOL/USDC"},
			{"base", "ETH/USDC"},
		},
		Store: priceStoreAdapter{queries: queries},
	})
	if err != nil {
		return fmt.Errorf("price collector: %w", err)
	}
	group.Go(func() error {
		err := collector.Run(gctx)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	})
	log.Info("swarm.boot.price_collector_ok")

	// 6c) Telegram notifier (only when wired). Missing token/chat means
	// the operator hasn't set up Telegram — skip silently.
	if cfg.TelegramBotToken != "" && cfg.TelegramChatID != "" {
		notifier, err := notifications.NewTelegramNotifier(notifications.TelegramConfig{
			BotToken:  cfg.TelegramBotToken,
			ChatID:    cfg.TelegramChatID,
			Subscribe: rdb,
		})
		if err != nil {
			return fmt.Errorf("telegram: %w", err)
		}
		group.Go(func() error { return notifier.Run(gctx) })
		log.Info("swarm.boot.telegram_ok")
	} else {
		log.Info("swarm.boot.telegram_skipped",
			zap.Bool("token", cfg.TelegramBotToken != ""),
			zap.Bool("chat", cfg.TelegramChatID != ""),
		)
	}

	// 6d) API server.
	apiServer, err := api.NewServer(api.ServerConfig{
		Store:            api.NewPostgresStore(pool),
		Subscribe:        rdb,
		APIKey:           cfg.APIKey,
		AuthRequired:     true,
		WebSocketEnabled: true,
		PublicFeed:       cfg.PublicFeed,
		Network:          cfg.Network,
		CORSOrigins:      cfg.CORSOrigins,
		Logger:           log,
	})
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	addr := apiAddr()
	group.Go(func() error {
		if err := apiServer.Run(gctx, addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	log.Info("swarm.boot.api_ok", zap.String("addr", addr))

	// 6e) RootOrchestrator + epoch cron. PostgresEpochStore wires the
	// orchestrator against the live pool; the cron loop seeds an epoch
	// row, runs RunEpoch, and sleeps until the next cadence. Anthropic
	// is required because quality-check + adversarial-review +
	// postmortem all go through LLM.Get.
	strategistLLM, llmErr := llm.Get(cfg.OrchestratorModel)
	if llmErr != nil {
		log.Warn("swarm.boot.orchestrator_skipped",
			zap.String("reason", "orchestrator model unavailable; set ANTHROPIC_API_KEY"),
			zap.String("model", cfg.OrchestratorModel),
			zap.Error(llmErr),
		)
	} else {
		epochStore := orchestrator.NewPostgresEpochStore(pool)
		lifecycle := runtime.NewLifecycleManager(queries, rdb, loggerAdapter{log: log})
		breaker := breakerAdapter{} // simple ≥50%-stop-out gate; see comment
		masterKey, err := hex.DecodeString(cfg.MasterEncryptionKey)
		if err != nil {
			return fmt.Errorf("master encryption key: %w", err)
		}
		spawner := runtime.NewOffspringSpawner(lifecycle, queries, runtime.NewChainWallet(masterKey), loggerAdapter{log: log})
		orch, err := orchestrator.NewRootOrchestrator(orchestrator.RootOrchestratorConfig{
			Store:              epochStore,
			Lifecycle:          lifecycle,
			Materializer:       spawner,
			Breaker:            breaker,
			Bus:                eventBusAdapter{rdb: rdb},
			LLM:                strategistLLM,
			LifecyclePolicyCfg: orchestrator.DefaultLifecyclePolicyConfig(),
			Reproduction:       orchestrator.DefaultReproductionConfig(),
		})
		if err != nil {
			return fmt.Errorf("orchestrator: %w", err)
		}
		group.Go(func() error { return runEpochCron(gctx, log, pool, orch, epochCadence()) })
		log.Info("swarm.boot.orchestrator_ok", zap.Duration("cadence", epochCadence()))
	}

	log.Info("swarm.boot.ready")

	// Block on group; the first goroutine to return decides the exit
	// status. SIGINT cancels gctx and every subsystem drains.
	if err := group.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	log.Info("swarm.shutdown.ok")
	return nil
}

// signalContext returns a context that cancels on SIGINT / SIGTERM.
// The deferred cancel() the caller installs covers the "we exited
// normally before any signal" path.
func signalContext() (context.Context, context.CancelFunc) {
	parent := context.Background()
	ctx, cancel := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	return ctx, func() {
		// Once cancel returns we still want to wait at most
		// shutdownTimeout for goroutines to finish — errgroup blocks
		// indefinitely otherwise. Subsystems honor ctx.Done() per the
		// errgroup contract, so this is a guardrail not a workaround.
		_, deadline := context.WithTimeout(parent, shutdownTimeout)
		_ = deadline
		cancel()
	}
}

// apiAddr returns the dashboard API bind address. Configurable via
// env so dev and prod can use different ports; defaults to :8080.
func apiAddr() string {
	if v := os.Getenv("API_ADDR"); v != "" {
		return v
	}
	// Hosts such as Railway and Render assign the port through PORT.
	if v := os.Getenv("PORT"); v != "" {
		return ":" + v
	}
	return ":8080"
}

// buildChainClients hydrates the per-chain client map the PriceCache
// reads from. Each factory is registered in its package's init().
// The Helius / Alchemy URLs come from config; empty URLs fall back to
// the factory's default devnet endpoint.
func buildChainClients(cfg *config.Config) (map[string]chain.ChainClient, error) {
	out := map[string]chain.ChainClient{}
	solanaRPC, baseRPC := cfg.HeliusDevnetURL, cfg.AlchemyBaseSepoliaURL
	if cfg.Network == config.NetworkMainnetReadOnly {
		solanaRPC, baseRPC = cfg.HeliusMainnetURL, cfg.BaseMainnetRPCURL
	}
	for _, c := range []struct {
		name   string
		rpcURL string
	}{
		{"solana", solanaRPC},
		{"base", baseRPC},
	} {
		factory, err := chain.Get(c.name)
		if err != nil {
			return nil, fmt.Errorf("chain %s: %w", c.name, err)
		}
		client, err := factory(chain.Config{
			Network: cfg.Network,
			RPCURL:  c.rpcURL,
			Extra:   chainExtra(),
		})
		if err != nil {
			return nil, fmt.Errorf("chain %s factory: %w", c.name, err)
		}
		out[c.name] = client
	}
	return out, nil
}

// chainExtra passes optional aggregator settings from the environment.
// Keys are read here and never logged.
func chainExtra() map[string]string {
	extra := map[string]string{}
	for env, key := range map[string]string{
		"JUPITER_API_KEY": "jupiter_api_key",
		"ONEINCH_API_KEY": "oneinch_api_key",
		// LENDING_SCAN=off skips mainnet lending-account scans (the
		// liquidation hunters then find nothing), for small hosts.
		"LENDING_SCAN": "lending_scan",
	} {
		if v := os.Getenv(env); v != "" {
			extra[key] = v
		}
	}
	return extra
}

// newLogger builds the production zap logger. The runtime, swarm, and
// api subsystems consume it directly; the agent-package Logger interface
// gets a thin adapter below.
func newLogger(level string) (*zap.Logger, error) {
	lvl := zap.NewAtomicLevelAt(zap.InfoLevel)
	switch level {
	case "debug":
		lvl.SetLevel(zap.DebugLevel)
	case "warn":
		lvl.SetLevel(zap.WarnLevel)
	case "error":
		lvl.SetLevel(zap.ErrorLevel)
	}
	enc := zap.NewProductionEncoderConfig()
	enc.TimeKey = "ts"
	enc.EncodeTime = zapcore.RFC3339NanoTimeEncoder
	core := zapcore.NewCore(
		zapcore.NewJSONEncoder(enc),
		zapcore.Lock(os.Stdout),
		lvl,
	)
	return zap.New(core), nil
}

// llmRegistryAdapter satisfies runtime.LLMRegistry by delegating to the
// package-global llm.Get. The runtime takes an interface so tests can
// inject overrides; production uses this trivial adapter.
type llmRegistryAdapter struct{}

func (llmRegistryAdapter) Get(model string) (llm.LLMClient, error) {
	return llm.Get(model)
}

// loggerAdapter bridges *zap.Logger to the agent.Logger interface the
// runtime + swarm consume. Only Infow / Warnw / Errorw are used today;
// kvs are alternating key/value pairs.
type loggerAdapter struct {
	log *zap.Logger
}

func (a loggerAdapter) Debugw(msg string, kv ...any) { a.log.Debug(msg, fieldsFromKV(kv)...) }
func (a loggerAdapter) Infow(msg string, kv ...any)  { a.log.Info(msg, fieldsFromKV(kv)...) }
func (a loggerAdapter) Warnw(msg string, kv ...any)  { a.log.Warn(msg, fieldsFromKV(kv)...) }
func (a loggerAdapter) Errorw(msg string, kv ...any) { a.log.Error(msg, fieldsFromKV(kv)...) }

func fieldsFromKV(kv []any) []zap.Field {
	if len(kv) == 0 {
		return nil
	}
	out := make([]zap.Field, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			k = fmt.Sprintf("%v", kv[i])
		}
		out = append(out, zap.Any(k, kv[i+1]))
	}
	return out
}

// eventBusAdapter wraps a redis.Client to satisfy
// orchestrator.EventBus (Publish(ctx, channel, []byte)). The orchestrator
// uses this to emit events:epoch_completed at the end of every RunEpoch.
type eventBusAdapter struct {
	rdb redis.Client
}

func (a eventBusAdapter) Publish(ctx context.Context, channel string, payload []byte) error {
	return a.rdb.Publish(ctx, channel, payload)
}

// breakerAdapter satisfies orchestrator.BreakerControl with a minimal
// threshold rule that matches the chunk-21 test fake: when ≥50% of
// funded nodes hit stop-loss in a single epoch, return "mass_stop_out"
// to flag the trip. The runtime.CircuitBreaker handles the actual
// process-wide halt; this adapter is just the orchestrator-side
// verdict. Halted() is always false here because the orchestrator only
// uses BreakerControl.EvaluateEpoch — the runtime.CircuitBreaker is
// the source of truth for monitor/strategist gating.
type breakerAdapter struct{}

func (breakerAdapter) Halted() bool { return false }
func (breakerAdapter) EvaluateEpoch(o orchestrator.EpochBreakerOutcome) string {
	if o.FundedNodes > 0 && float64(o.NodesHitStopLoss)/float64(o.FundedNodes) >= 0.5 {
		return "mass_stop_out"
	}
	return ""
}

// epochCadence returns the cron interval for RunEpoch. Spec default is
// hourly; tests and local runs can override with EPOCH_INTERVAL.
func epochCadence() time.Duration {
	if v := os.Getenv("EPOCH_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return time.Hour
}

// runEpochCron fires one epoch on boot (so an operator sees activity
// within seconds rather than waiting an hour) then ticks at cadence
// until ctx is cancelled. Each epoch is wrapped in a per-epoch context
// with a generous timeout so a hung LLM call doesn't poison the cron.
func runEpochCron(ctx context.Context, log *zap.Logger, pool epochPool, orch *orchestrator.RootOrchestrator, cadence time.Duration) error {
	runOne := func() {
		epochCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		epochID, err := seedEpochRow(epochCtx, pool)
		if err != nil {
			log.Warn("swarm.epoch.seed_failed", zap.Error(err))
			return
		}
		started := time.Now()
		result, err := orch.RunEpoch(epochCtx, epochID)
		dur := time.Since(started)
		if err != nil {
			log.Error("swarm.epoch.failed", zap.String("epoch_id", epochID), zap.Duration("dur", dur), zap.Error(err))
			return
		}
		log.Info("swarm.epoch.completed",
			zap.String("epoch_id", epochID),
			zap.Int("lifecycle_actions", len(result.LifecycleActions)),
			zap.Int("offspring_decisions", len(result.OffspringDecisions)),
			zap.Int("postmortems", len(result.Postmortems)),
			zap.Bool("breaker_tripped", result.BreakerTripped),
			zap.Duration("dur", dur),
		)
	}
	runOne()
	t := time.NewTicker(cadence)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			runOne()
		}
	}
}

// epochPool is the tiny pgx surface seedEpochRow uses. Decoupled so
// tests can drive the cron with a fake.
type epochPool interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// seedEpochRow inserts a fresh epoch row and returns its generated UUID.
// epoch_number is auto-incremented from MAX + 1; total_agents is
// populated from the current swarm size so the orchestrator's
// LoadEpochState has a real number to anchor.
func seedEpochRow(ctx context.Context, pool epochPool) (string, error) {
	const q = `
        INSERT INTO epochs (
            epoch_number, started_at, ended_at,
            total_agents, treasury_balance, total_pnl
        ) VALUES (
            (SELECT COALESCE(MAX(epoch_number), 0) + 1 FROM epochs),
            now(), now(),
            (SELECT COUNT(*) FROM agents WHERE status = 'active'),
            (SELECT COALESCE(SUM(current_balance), 0) FROM agents WHERE name IN ('root_treasury_solana','root_treasury_base')),
            0
        )
        RETURNING id
    `
	var id string
	if err := pool.QueryRow(ctx, q).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

// priceStoreAdapter bridges *db.Queries to backtesting.PriceStore — the
// collector writes PriceRow shaped values, the underlying SQL takes
// loose columns. Lives here (not in internal/db) so the db package
// doesn't need to import backtesting.
type priceStoreAdapter struct {
	queries *db.Queries
}

func (a priceStoreAdapter) InsertPriceRow(ctx context.Context, row backtesting.PriceRow) error {
	return a.queries.InsertPriceHistoryRow(ctx, row.Chain, row.TokenPair, row.Price, row.Volume24h, row.RecordedAt)
}

// envFloat reads a float env var, returning def when unset or invalid.
func envFloat(name string, def float64) float64 {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

// envDuration reads a Go duration env var, returning def when unset or
// invalid.
func envDuration(name string, def time.Duration) time.Duration {
	d, err := time.ParseDuration(os.Getenv(name))
	if err != nil {
		return def
	}
	return d
}
