// Command sim runs Cambrian's evolutionary loop offline against a
// simulated market and writes a run bundle the showcase site renders.
//
//	go run ./cmd/sim                              # offline brain, 30 epochs
//	ANTHROPIC_API_KEY=... go run ./cmd/sim -budget 5   # Claude as the brain
//
// With ANTHROPIC_API_KEY set the agents' strategists, the offspring
// quality check and bull/bear review, reflective prompt mutation and
// postmortems all call Claude, under a hard spend cap (-budget). Without
// a key a deterministic stand-in makes strategist decisions, labelled
// as such in the bundle. No real chain or funds are touched either way.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"

	"github.com/veermshah/cambrian/internal/config"
	"github.com/veermshah/cambrian/internal/llm"
	"github.com/veermshah/cambrian/internal/sim"
)

type indexEntry struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	File      string `json:"file"`
	CreatedAt string `json:"created_at"`
	Mode      string `json:"mode"`
	Brain     string `json:"brain"`
}

func main() {
	var (
		seed     = flag.Uint64("seed", 7, "random seed; same seed, same market and run")
		epochs   = flag.Int("epochs", 30, "evolution epochs (one simulated day each)")
		holdout  = flag.Int("holdout-days", 10, "days of sealed market scored once at the end")
		brain    = flag.String("brain", "auto", "claude, offline, or auto (claude when ANTHROPIC_API_KEY is set)")
		budget   = flag.Float64("budget", 5, "hard cap on Claude spend for this run, USD")
		selector = flag.String("selector", "clade", "parent selector: clade (Huxley-Gödel Machine) or dgm")
		orch     = flag.String("orchestrator-model", "", "model for reviews, reflection and postmortems (default ORCHESTRATOR_MODEL or claude-opus-5-5)")
		outDir   = flag.String("out", "site/public/runs", "directory for the bundle and index.json")
		title    = flag.String("title", "", "run title shown on the site")
	)
	flag.Parse()

	key := os.Getenv("ANTHROPIC_API_KEY")
	mode := *brain
	if mode == "auto" {
		mode = sim.BrainOffline
		if key != "" {
			mode = sim.BrainClaude
		}
	}
	if mode == sim.BrainClaude {
		if key == "" {
			fail("-brain claude needs ANTHROPIC_API_KEY")
		}
		llm.Configure(key, os.Getenv("OPENAI_API_KEY"))
		llm.SetSpendCap(*budget)
	}
	model := *orch
	if model == "" {
		model = os.Getenv("ORCHESTRATOR_MODEL")
	}
	if model == "" {
		model = config.DefaultOrchestratorModel
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, err := sim.NewRunner(sim.Config{
		Seed: *seed, Epochs: *epochs, HoldoutDays: *holdout, Brain: mode,
		OrchestratorModel: model, Selector: *selector, BudgetUSD: *budget, Title: *title,
		Logf: func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) },
	})
	if err != nil {
		fail(err.Error())
	}
	b, err := r.Run(ctx)
	if err != nil {
		fail(err.Error())
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fail(err.Error())
	}
	file := b.Run.ID + ".json"
	body, _ := json.Marshal(b)
	if err := os.WriteFile(filepath.Join(*outDir, file), body, 0o644); err != nil {
		fail(err.Error())
	}
	if err := updateIndex(*outDir, indexEntry{
		ID: b.Run.ID, Title: b.Run.Title, File: file, CreatedAt: b.Run.CreatedAt, Mode: b.Run.Mode, Brain: b.Run.Brain,
	}); err != nil {
		fail(err.Error())
	}
	dead := 0
	for _, a := range b.Agents {
		if a.Status == "dead" {
			dead++
		}
	}
	fmt.Fprintf(os.Stderr, "wrote %s: %d agents (%d died), %d proposals, LLM spend $%.4f over %d calls\n",
		filepath.Join(*outDir, file), len(b.Agents), dead, len(b.Proposals), b.Run.LLMSpendUSD, b.Run.LLMCalls)
	fmt.Fprintf(os.Stderr, "holdout: evolved mean %+.2f, seeds mean %+.2f, buy-and-hold %+.2f USD\n",
		b.Holdout.EvolvedMeanUSD, b.Holdout.SeedsMeanUSD, b.Holdout.BuyAndHoldUSD)
}

// updateIndex adds or replaces the run in index.json, newest first.
func updateIndex(dir string, e indexEntry) error {
	path := filepath.Join(dir, "index.json")
	var idx struct {
		Runs []indexEntry `json:"runs"`
	}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &idx)
	}
	out := []indexEntry{e}
	for _, r := range idx.Runs {
		if r.ID != e.ID {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	idx.Runs = out
	body, _ := json.MarshalIndent(idx, "", "  ")
	return os.WriteFile(path, append(body, '\n'), 0o644)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "sim:", msg)
	os.Exit(1)
}
