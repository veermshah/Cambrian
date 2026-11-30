package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBundleSourceLocations(t *testing.T) {
	dir := runsDir(t)
	// A directory with bundles but no index.json.
	noIndex := t.TempDir()
	for _, f := range []string{"sim-7-offline.json", "sample.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(noIndex, f), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(noIndex, "notes.json"), []byte(`{"hello":"world"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		loc    string
		runs   []string
		newest string
		agents int
	}{
		{"directory with index", dir, []string{"sim-7-offline", "sample"}, "sim-7-offline", 22},
		{"index file", filepath.Join(dir, "index.json"), []string{"sim-7-offline", "sample"}, "sim-7-offline", 22},
		{"single bundle", filepath.Join(dir, "sample.json"), []string{"sample"}, "sample", 44},
		{"directory without index", noIndex, []string{"sim-7-offline", "sample"}, "sim-7-offline", 22},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src, err := NewBundleSource(c.loc)
			if err != nil {
				t.Fatal(err)
			}
			runs, err := src.ListRuns(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, r := range runs {
				ids = append(ids, r.ID)
			}
			if strings.Join(ids, ",") != strings.Join(c.runs, ",") {
				t.Fatalf("runs = %v, want %v", ids, c.runs)
			}
			b, err := src.Load(context.Background(), "")
			if err != nil {
				t.Fatal(err)
			}
			if b.Run.ID != c.newest || len(b.Agents) != c.agents {
				t.Fatalf("default run %s with %d agents, want %s with %d", b.Run.ID, len(b.Agents), c.newest, c.agents)
			}
			if _, err := src.Load(context.Background(), "missing"); err == nil || !strings.Contains(err.Error(), "available runs") {
				t.Fatalf("unknown run should list available runs, got %v", err)
			}
		})
	}
}

func TestBundleSourceErrors(t *testing.T) {
	if _, err := NewBundleSource(""); err == nil {
		t.Error("empty location should fail")
	}
	if _, err := NewBundleSource(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("missing path should fail")
	}
	empty := t.TempDir()
	src, err := NewBundleSource(empty)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.ListRuns(context.Background()); err == nil || !strings.Contains(err.Error(), "no run bundles") {
		t.Errorf("empty dir: got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(bad, []byte(`{"something":"else"}`), 0o600)
	src, _ = NewBundleSource(bad)
	if _, err := src.ListRuns(context.Background()); err == nil || !strings.Contains(err.Error(), "neither a run index nor a run bundle") {
		t.Errorf("non-bundle file: got %v", err)
	}
}

// TestBundleSourceHTTP serves the repo's runs directory the way the
// deployed site does and checks index resolution, caching and errors.
func TestBundleSourceHTTP(t *testing.T) {
	var hits atomic.Int32
	fs := http.FileServer(http.Dir(runsDir(t)))
	ts := httptest.NewServer(http.StripPrefix("/runs", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fs.ServeHTTP(w, r)
	})))
	defer ts.Close()

	for _, loc := range []string{ts.URL + "/runs/index.json", ts.URL + "/runs", ts.URL + "/runs/"} {
		t.Run(loc, func(t *testing.T) {
			hits.Store(0)
			src, err := NewBundleSource(loc)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(src.Describe(), "/runs/index.json") {
				t.Errorf("describe = %q", src.Describe())
			}
			for i := 0; i < 3; i++ {
				b, err := src.Load(context.Background(), "sim-7-offline")
				if err != nil {
					t.Fatal(err)
				}
				if len(b.Agents) != 22 {
					t.Fatalf("agents = %d", len(b.Agents))
				}
			}
			if n := hits.Load(); n != 2 { // index once, bundle once
				t.Errorf("HTTP requests = %d, want 2 (results should be cached)", n)
			}
		})
	}

	src, _ := NewBundleSource(ts.URL + "/runs/missing.json")
	if _, err := src.ListRuns(context.Background()); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("missing remote doc: got %v", err)
	}
}

func TestResolveRelative(t *testing.T) {
	cases := []struct{ index, file, want string }{
		{"https://x.app/runs/index.json", "a.json", "https://x.app/runs/a.json"},
		{"https://x.app/runs/index.json", "/other/b.json", "https://x.app/other/b.json"},
		{"/data/runs/index.json", "a.json", "/data/runs/a.json"},
		{"/data/runs/index.json", "/abs/a.json", "/abs/a.json"},
	}
	for _, c := range cases {
		got, err := resolveRelative(c.index, c.file)
		if err != nil || got != c.want {
			t.Errorf("resolveRelative(%q, %q) = %q, %v; want %q", c.index, c.file, got, err, c.want)
		}
	}
	if _, err := resolveRelative("https://x.app/runs/index.json", "file:///etc/passwd"); err == nil {
		t.Error("non-http scheme in a remote index should be refused")
	}
}
