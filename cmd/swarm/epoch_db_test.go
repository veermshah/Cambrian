package main

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/veermshah/cambrian/internal/agent/tasks"
	"github.com/veermshah/cambrian/internal/api"
	"github.com/veermshah/cambrian/internal/chain"
	"github.com/veermshah/cambrian/internal/db"
	"github.com/veermshah/cambrian/internal/orchestrator"
	"github.com/veermshah/cambrian/internal/runtime"
)

// testPool returns a migrated, empty database: TEST_DATABASE_URL when
// set, otherwise a throwaway container, otherwise the test is skipped.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("TESTCONTAINERS_DISABLED") == "1" {
			t.Skip("no TEST_DATABASE_URL and testcontainers disabled")
		}
		testcontainers.SkipIfProviderIsNotHealthy(t)
		c, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("cambrian_test"), tcpostgres.WithUsername("cambrian"), tcpostgres.WithPassword("cambrian"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).WithStartupTimeout(2*time.Minute)))
		if err != nil {
			t.Fatalf("start postgres: %v", err)
		}
		t.Cleanup(func() { _ = c.Terminate(context.Background()) })
		if url, err = c.ConnectionString(ctx, "sslmode=disable"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Run(url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE agents, epochs, llm_spend CASCADE`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func testWallets(name string) (*chain.Wallet, error) {
	return runtime.NewChainWallet(make([]byte, 32))(name)
}

// TestLiveEpochs_SettleBreedAndKill walks the live swarm's whole loop on
// a real database: books open, a winner earns the right to breed and has a
// child, a loser dies with a written record, and the founders keep the
// population up. Time is moved by rewriting settled_at.
func TestLiveEpochs_SettleBreedAndKill(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := db.NewQueries(pool)
	life := runtime.NewLifecycleManager(q, nil, nil)
	store := orchestrator.NewPostgresEpochStore(pool)
	seed := uint64(0)
	orch, err := orchestrator.NewRootOrchestrator(orchestrator.RootOrchestratorConfig{
		Store: store, Lifecycle: life, Breaker: breakerAdapter{}, Bus: noopBus{},
		Materializer:       runtime.NewOffspringSpawner(life, q, testWallets, nil),
		LifecyclePolicyCfg: liveLifecyclePolicy(), Reproduction: liveReproduction(),
		MaxPopulation: 4, PromoteAfterEpochs: promoteAfterEpochs,
		RNG: func() *rand.Rand { seed++; return rand.New(rand.NewPCG(seed, 1)) },
	})
	if err != nil {
		t.Fatal(err)
	}

	spawn := func(name, task, class string) string {
		w, err := testWallets("solana")
		if err != nil {
			t.Fatal(err)
		}
		id, err := life.Spawn(ctx, db.Agent{
			Name: name, Chain: "solana", TaskType: task, NodeClass: class,
			WalletAddress: w.Address, WalletKeyEncrypted: w.KeyEncrypted,
			StrategyConfig: tasks.DefaultConfigJSON(task, "solana"), StrategistPrompt: "p",
		}, "test")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	treasury := spawn("root_treasury_solana", "momentum", "funded")
	winner := spawn("winner", "cross_chain_yield", "shadow")
	loser := spawn("loser", "momentum", "funded")

	equity := map[string]float64{winner: 1000, loser: 1000}
	save := func() {
		for id, e := range equity {
			if err := q.SaveTaskState(ctx, id, json.RawMessage(`{}`), e, 1000); err != nil {
				t.Fatal(err)
			}
		}
	}
	save()

	births, deaths := 0, 0
	for day := 1; day <= 7; day++ {
		equity[winner] += 5
		equity[loser] -= 3
		save()
		if _, err := pool.Exec(ctx, `UPDATE agents SET settled_at = settled_at - interval '1 day' WHERE settled_at IS NOT NULL`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE epochs SET started_at = started_at - interval '1 day'`); err != nil {
			t.Fatal(err)
		}
		id, err := claimEpoch(ctx, pool, 24*time.Hour)
		if err != nil {
			t.Fatalf("day %d: claim: %v", day, err)
		}
		if _, err := claimEpoch(ctx, pool, 24*time.Hour); err != errNotDue {
			t.Fatalf("day %d: a second claim must not be due, got %v", day, err)
		}
		res, err := orch.RunEpoch(ctx, id)
		if err != nil {
			t.Fatalf("day %d: %v", day, err)
		}
		for _, d := range res.OffspringDecisions {
			if d.Outcome == orchestrator.OffspringMaterialized {
				births++
			}
		}
		deaths += len(res.Postmortems)
		if day == 1 {
			for _, l := range res.Ledgers {
				if l.AgentID == winner && math.Abs(l.RealizedNetProfit-(5-orchestrator.RentPerDayUSD)) > 1e-3 {
					t.Errorf("winner day 1 net = %v, want 4.95", l.RealizedNetProfit)
				}
			}
		}
	}
	if births == 0 {
		t.Error("a profitable, promoted agent never had a child")
	}
	if deaths == 0 {
		t.Error("an agent that lost money every day never died")
	}

	row := func(id string) (status, class, reason string, bal, pnl float64) {
		if err := pool.QueryRow(ctx, `SELECT status, node_class, COALESCE(kill_reason,''), current_balance, total_pnl FROM agents WHERE id=$1`, id).
			Scan(&status, &class, &reason, &bal, &pnl); err != nil {
			t.Fatal(err)
		}
		return
	}
	if st, class, _, bal, pnl := row(winner); st != "active" || class != "funded" || math.Abs(bal-1000-pnl) > 1e-6 || pnl < 34 {
		t.Errorf("winner: %s %s balance %v pnl %v", st, class, bal, pnl)
	}
	if st, _, reason, _, _ := row(loser); st != "dead" || reason != "consecutive_losing_epochs" {
		t.Errorf("loser: %s %q", st, reason)
	}
	if st, _, _, _, _ := row(treasury); st != "active" {
		t.Errorf("the treasury row must not be judged like an agent, got %s", st)
	}

	h, err := api.NewPostgresStore(pool).PublicHistory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Epochs) != 7 || h.ScheduleAnchor.IsZero() {
		t.Errorf("history: %d epochs, anchor %v", len(h.Epochs), h.ScheduleAnchor)
	}
	born, died, child := 0, 0, false
	for _, e := range h.Epochs {
		born, died = born+e.Born, died+e.Died
	}
	for _, n := range h.Tree {
		child = child || n.ParentID == winner
	}
	if born != births || died != deaths || !child {
		t.Errorf("history says born %d died %d child %v; epochs said %d and %d", born, died, child, births, deaths)
	}

	// Founders restore a thinned swarm.
	f := founders{spawner: life, wallets: testWallets, min: 6,
		living: func(context.Context) ([]founderNiche, error) { return []founderNiche{{"momentum", "solana"}}, nil }}
	if n, err := f.topUp(ctx, "abcd-1"); err != nil || n != 5 {
		t.Errorf("founders: %d, %v", n, err)
	}
}

func TestSpendAndStrategistMemory(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := db.NewQueries(pool)
	now := time.Now()
	for range 2 {
		if err := q.AddLLMSpend(ctx, now, 0.25); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := q.MonthlyLLMSpend(ctx, now); err != nil || got != 0.5 {
		t.Errorf("this month = %v, %v", got, err)
	}
	if got, err := q.MonthlyLLMSpend(ctx, now.AddDate(0, 2, 0)); err != nil || got != 0 {
		t.Errorf("another month = %v, %v", got, err)
	}
	if at, err := q.LastStrategistAt(ctx, "00000000-0000-0000-0000-000000000000"); err != nil || !at.IsZero() {
		t.Errorf("never thought = %v, %v", at, err)
	}
}
