// Command cambrian-mcp serves Cambrian's swarm history to MCP clients
// such as Claude Code and Claude Desktop.
//
//	cambrian-mcp                          # stdio, bundles from ./site/public/runs or the deployed site
//	cambrian-mcp -runs ./runs -run sim-7-offline
//	cambrian-mcp -live                    # live swarm API (CAMBRIAN_API_URL, CAMBRIAN_API_KEY)
//	cambrian-mcp -http 127.0.0.1:8765     # streamable HTTP at /mcp
//	cambrian-mcp -check                   # print the run summary and exit
//
// stdout carries the MCP protocol in stdio mode, so all logs go to
// stderr. The API key is read from the environment only and never logged.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/veermshah/cambrian/internal/mcpserver"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

const (
	// localRuns is where the recorded bundles live in a repo checkout.
	localRuns = "site/public/runs"
	// siteRuns is the deployed showcase's run index.
	siteRuns = "https://cambrian-phi.vercel.app/runs/index.json"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "cambrian-mcp:", err)
		os.Exit(1)
	}
}

type config struct {
	runs    string
	run     string
	live    bool
	apiURL  string
	httpAdr string
	check   bool
	verbose bool
}

func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("cambrian-mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.runs, "runs", "", "run bundles: a directory, index.json, bundle .json, or http(s) URL "+
		"(default $CAMBRIAN_RUNS, else ./"+localRuns+" if present, else "+siteRuns+")")
	fs.StringVar(&c.run, "run", "", "default run id for tools that get none (default: newest)")
	fs.BoolVar(&c.live, "live", false, "read the live swarm REST API instead of bundles (needs CAMBRIAN_API_URL and CAMBRIAN_API_KEY)")
	fs.StringVar(&c.apiURL, "api-url", "", "live API base URL (overrides $CAMBRIAN_API_URL; the key is only read from $CAMBRIAN_API_KEY)")
	fs.StringVar(&c.httpAdr, "http", "", "serve streamable HTTP on this address (e.g. 127.0.0.1:8765) instead of stdio")
	fs.BoolVar(&c.check, "check", false, "load the source, print the run summary, and exit")
	fs.BoolVar(&c.verbose, "v", false, "log SDK activity to stderr")
	showVersion := fs.Bool("version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: cambrian-mcp [flags]\n\nServes Cambrian run history over MCP (stdio by default).\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *showVersion {
		fmt.Fprintln(stderr, "cambrian-mcp", version)
		return c, errVersion
	}
	if c.live && c.runs != "" {
		return c, errors.New("-live and -runs are mutually exclusive")
	}
	return c, nil
}

var errVersion = errors.New("version printed")

// resolveRuns picks the bundle location: flag, env, local checkout, site.
func resolveRuns(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if env := strings.TrimSpace(os.Getenv("CAMBRIAN_RUNS")); env != "" {
		return env
	}
	if fi, err := os.Stat(localRuns); err == nil && fi.IsDir() {
		return localRuns
	}
	return siteRuns
}

func buildSource(ctx context.Context, c config) (mcpserver.Source, error) {
	if c.live {
		url := c.apiURL
		if url == "" {
			url = os.Getenv("CAMBRIAN_API_URL")
		}
		if url == "" {
			return nil, errors.New("-live needs CAMBRIAN_API_URL (or -api-url)")
		}
		return mcpserver.NewLiveSource(url, os.Getenv("CAMBRIAN_API_KEY"))
	}
	loc := resolveRuns(c.runs)
	src, err := mcpserver.NewBundleSource(loc)
	if err != nil {
		return nil, err
	}
	// Fail fast on local data; remote data is fetched on first use so a
	// slow network does not stall the client's startup handshake.
	if !strings.HasPrefix(loc, "http://") && !strings.HasPrefix(loc, "https://") {
		if _, err := src.Load(ctx, c.run); err != nil {
			return nil, err
		}
	}
	return src, nil
}

func run(args []string, stdout, stderr io.Writer) error {
	c, err := parseFlags(args, stderr)
	if errors.Is(err, errVersion) || errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	src, err := buildSource(ctx, c)
	if err != nil {
		return err
	}
	// The SDK logs routine disconnects at error level, so stay quiet
	// unless asked; real failures still come back from run as errors.
	var logger *slog.Logger
	if c.verbose {
		logger = slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	srv := mcpserver.New(src, &mcpserver.Options{Version: version, Logger: logger, DefaultRun: c.run})

	if c.check {
		return check(ctx, srv, c.run, stdout)
	}
	if c.httpAdr != "" {
		return serveHTTP(ctx, srv, c.httpAdr, src.Describe(), stderr)
	}
	if c.verbose {
		fmt.Fprintf(stderr, "cambrian-mcp %s: stdio, %s\n", version, src.Describe())
	}
	err = srv.Run(ctx, &mcp.StdioTransport{})
	// A client that hangs up mid-request surfaces as the SDK's internal
	// "server is closing: EOF" error, which cannot be matched with
	// errors.Is; treat any EOF, or our own interrupt, as a normal exit.
	if err != nil && (errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || strings.HasSuffix(err.Error(), "EOF")) {
		return nil
	}
	return err
}

// check runs one real tool call through an in-memory client, which
// exercises the same path an MCP client takes.
func check(ctx context.Context, srv *mcp.Server, run string, stdout io.Writer) error {
	ct, st := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return err
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "cambrian-mcp-check", Version: version}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return err
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "run_summary", Arguments: map[string]any{"run": run}})
	if err != nil {
		return err
	}
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			fmt.Fprintln(stdout, t.Text)
		}
	}
	if res.IsError {
		return errors.New("run_summary failed")
	}
	return nil
}

func serveHTTP(ctx context.Context, srv *mcp.Server, addr, what string, stderr io.Writer) error {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	hs := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	fmt.Fprintf(stderr, "cambrian-mcp %s: streamable HTTP on http://%s/mcp, %s\n", version, addr, what)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return hs.Shutdown(shutdown)
	}
}
