package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/veermshah/cambrian/internal/mcpserver"
)

func newServerForTest(src mcpserver.Source) *mcp.Server { return mcpserver.New(src, nil) }

// TestMain lets the test binary double as the server: when
// CAMBRIAN_MCP_AS_SERVER is set it runs main() over stdio, so the stdio
// test below talks to a real subprocess.
func TestMain(m *testing.M) {
	if os.Getenv("CAMBRIAN_MCP_AS_SERVER") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func repoRuns(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "internal", "mcpserver", "testdata", "runs"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-check", "-runs", repoRuns(t)}, &stdout, &stderr); err != nil {
		t.Fatalf("run: %v (stderr %s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[sim-7-offline]") || !strings.Contains(stdout.String(), "Holdout") {
		t.Errorf("unexpected -check output:\n%s", stdout.String())
	}

	stdout.Reset()
	if err := run([]string{"-check", "-runs", repoRuns(t), "-run", "sample"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "[sample]") {
		t.Errorf("-run not honored:\n%s", stdout.String())
	}
}

func TestFlagErrors(t *testing.T) {
	t.Setenv("CAMBRIAN_API_URL", "")
	t.Setenv("CAMBRIAN_API_KEY", "")
	cases := []struct {
		args   []string
		errHas string
	}{
		{[]string{"-runs", filepath.Join(t.TempDir(), "missing")}, "runs location"},
		{[]string{"-runs", repoRuns(t), "-run", "nope"}, "available runs"},
		{[]string{"-live"}, "CAMBRIAN_API_URL"},
		{[]string{"-live", "-api-url", "http://127.0.0.1:1"}, "CAMBRIAN_API_KEY"},
		{[]string{"-live", "-runs", "x"}, "mutually exclusive"},
		{[]string{"stray"}, "unexpected arguments"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		err := run(c.args, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), c.errHas) {
			t.Errorf("%v: want error containing %q, got %v", c.args, c.errHas, err)
		}
	}
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-version"}, &stdout, &stderr); err != nil || !strings.Contains(stderr.String(), "cambrian-mcp") {
		t.Errorf("-version: err %v, stderr %q", err, stderr.String())
	}
}

func TestResolveRuns(t *testing.T) {
	t.Setenv("CAMBRIAN_RUNS", "")
	if got := resolveRuns("/explicit"); got != "/explicit" {
		t.Errorf("flag should win, got %s", got)
	}
	t.Setenv("CAMBRIAN_RUNS", "/from/env")
	if got := resolveRuns(""); got != "/from/env" {
		t.Errorf("env should be next, got %s", got)
	}
	t.Setenv("CAMBRIAN_RUNS", "")
	t.Chdir(filepath.Join("..", ".."))
	if got := resolveRuns(""); got != localRuns {
		t.Errorf("repo checkout should use %s, got %s", localRuns, got)
	}
	t.Chdir(t.TempDir())
	if got := resolveRuns(""); got != siteRuns {
		t.Errorf("elsewhere should fall back to %s, got %s", siteRuns, got)
	}
}

// TestStdioSubprocess launches the server as a child process and talks
// MCP to it over stdin/stdout, exactly as Claude Code or Desktop would.
func TestStdioSubprocess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-runs", repoRuns(t))
	cmd.Env = append(os.Environ(), "CAMBRIAN_MCP_AS_SERVER=1")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "why_did_it_die", Arguments: map[string]any{"agent": "aysheaia minor"}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError || !strings.Contains(text, "Aysheaia minor (ag-008) died in epoch 5") {
		t.Fatalf("unexpected result: %s", text)
	}
}

// TestStreamableHTTP serves the -http mode and connects a client.
func TestStreamableHTTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var stderr bytes.Buffer
	go func() {
		c := config{runs: repoRuns(t), httpAdr: addr}
		src, err := buildSource(ctx, c)
		if err != nil {
			done <- err
			return
		}
		done <- serveHTTP(ctx, newServerForTest(src), addr, src.Describe(), &stderr)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not come up: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "http://" + addr + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "leaderboard", Arguments: map[string]any{"limit": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, "Marrella socialis") {
		t.Errorf("unexpected leaderboard: %s", text)
	}
	cs.Close()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("serveHTTP: %v", err)
	}
}
