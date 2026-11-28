package sim

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func smallRun(t *testing.T, seed uint64) *Bundle {
	t.Helper()
	r, err := NewRunner(Config{Seed: seed, Epochs: 12, HoldoutDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRunProducesConsistentBundle(t *testing.T) {
	b := smallRun(t, 3)
	if len(b.Epochs) != 12 {
		t.Fatalf("epochs = %d, want 12", len(b.Epochs))
	}
	ids := map[string]*AgentRecord{}
	for _, a := range b.Agents {
		ids[a.ID] = a
	}
	for _, a := range b.Agents {
		if a.Origin == "seed" {
			if a.ParentID != nil {
				t.Errorf("seed %s has a parent", a.ID)
			}
			continue
		}
		if a.ParentID == nil || ids[*a.ParentID] == nil {
			t.Errorf("child %s has no known parent", a.ID)
		}
		if a.Generation < 1 {
			t.Errorf("child %s generation %d", a.ID, a.Generation)
		}
	}
	for _, p := range b.Proposals {
		if p.Verdict == "approved" && (p.ChildID == nil || ids[*p.ChildID] == nil) {
			t.Errorf("approved proposal %s has no child", p.ID)
		}
		if p.Verdict == "rejected" && p.RejectedAt == nil {
			t.Errorf("rejected proposal %s has no gate", p.ID)
		}
	}
	for _, d := range b.Decisions {
		if !strings.HasPrefix(d.Reasoning, "[offline stand-in]") && !strings.HasPrefix(d.Reasoning, "parse_error") {
			t.Fatalf("offline decision not labelled: %q", d.Reasoning)
		}
	}
	if b.Run.Brain != BrainOffline || b.Run.Mode != "simulation" {
		t.Errorf("run meta = %+v", b.Run)
	}
	if b.Market.HoldoutStartsAt == "" || len(b.Holdout.Seeds) != len(DefaultSeeds()) {
		t.Errorf("holdout not recorded: %+v", b.Holdout)
	}
	if _, err := json.Marshal(b); err != nil {
		t.Fatal(err)
	}
}

func TestRunIsDeterministicForASeed(t *testing.T) {
	a, b := smallRun(t, 5), smallRun(t, 5)
	if len(a.Agents) != len(b.Agents) || a.Holdout.EvolvedMeanUSD != b.Holdout.EvolvedMeanUSD {
		t.Fatalf("same seed, different runs: %d/%d agents, holdout %v/%v",
			len(a.Agents), len(b.Agents), a.Holdout.EvolvedMeanUSD, b.Holdout.EvolvedMeanUSD)
	}
}
