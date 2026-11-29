package mcpserver

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
)

// runsDir is the repo's recorded bundles (site/public/runs).
func runsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "site", "public", "runs")
}

func simSource(t *testing.T) *BundleSource {
	t.Helper()
	src, err := NewBundleSource(runsDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// simView loads a run from the repo's bundles ("" = sim-7-offline).
func simView(t *testing.T, run string) *runView {
	t.Helper()
	b, err := simSource(t).Load(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	return newRunView(b)
}

// testServer returns the tool handlers bound to the repo's bundles.
func testServer(t *testing.T) *server {
	return &server{src: simSource(t)}
}
