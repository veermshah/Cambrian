package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// RunInfo is one entry in a source's run list.
type RunInfo struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	Mode      string `json:"mode"`
	Brain     string `json:"brain"`
	// Location is where the bundle lives (file path or URL). It is
	// internal plumbing and never shown to the model.
	Location string `json:"-"`
}

// Source is where the server reads swarm history from. Implementations
// must be safe for concurrent use.
type Source interface {
	// Describe names the source for humans, e.g. "run bundles in ./runs".
	Describe() string
	// ListRuns returns the available runs, newest first.
	ListRuns(ctx context.Context) ([]RunInfo, error)
	// Load returns one run. An empty id means the default (newest) run.
	Load(ctx context.Context, id string) (*Bundle, error)
}

// maxDocBytes caps any single index or bundle document. The recorded
// 30-epoch bundle is about 0.7 MB, so this leaves plenty of room.
const maxDocBytes = 128 << 20

// BundleSource reads run bundles written by cmd/sim. The location can be
// a directory (index.json is used when present, otherwise every *.json
// bundle in it), an index.json file, a single bundle file, or an http(s)
// URL to an index.json, a bundle, or a directory that serves index.json.
type BundleSource struct {
	loc    string
	remote *url.URL
	client *http.Client

	mu      sync.Mutex
	runs    []RunInfo
	bundles map[string]*Bundle
}

// NewBundleSource validates loc and returns a source for it. Local paths
// are checked eagerly; URLs are only fetched on first use.
func NewBundleSource(loc string) (*BundleSource, error) {
	loc = strings.TrimSpace(loc)
	if loc == "" {
		return nil, errors.New("runs location is empty")
	}
	s := &BundleSource{loc: loc, bundles: map[string]*Bundle{}}
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		u, err := url.Parse(loc)
		if err != nil {
			return nil, fmt.Errorf("parse runs URL: %w", err)
		}
		if !strings.HasSuffix(u.Path, ".json") {
			u = u.JoinPath("index.json")
		}
		s.remote = u
		s.client = &http.Client{Timeout: 30 * time.Second}
		return s, nil
	}
	if _, err := os.Stat(loc); err != nil {
		return nil, fmt.Errorf("runs location: %w", err)
	}
	return s, nil
}

// Describe implements Source.
func (s *BundleSource) Describe() string {
	if s.remote != nil {
		return "run bundles from " + s.remote.String()
	}
	return "run bundles in " + s.loc
}

// indexDoc is the shape of site/public/runs/index.json.
type indexDoc struct {
	Runs []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		File      string `json:"file"`
		CreatedAt string `json:"created_at"`
		Mode      string `json:"mode"`
		Brain     string `json:"brain"`
	} `json:"runs"`
}

// sniffDoc tells an index apart from a bundle without decoding the
// whole bundle.
type sniffDoc struct {
	Runs          json.RawMessage `json:"runs"`
	SchemaVersion *int            `json:"schema_version"`
	Run           *RunMeta        `json:"run"`
}

// ListRuns implements Source.
func (s *BundleSource) ListRuns(ctx context.Context) ([]RunInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs != nil {
		return append([]RunInfo(nil), s.runs...), nil
	}
	runs, err := s.discover(ctx)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, fmt.Errorf("no run bundles found in %s", s.where())
	}
	sort.SliceStable(runs, func(i, j int) bool { return newer(runs[i].CreatedAt, runs[j].CreatedAt) })
	s.runs = runs
	return append([]RunInfo(nil), runs...), nil
}

func (s *BundleSource) where() string {
	if s.remote != nil {
		return s.remote.String()
	}
	return s.loc
}

func (s *BundleSource) discover(ctx context.Context) ([]RunInfo, error) {
	if s.remote != nil {
		return s.discoverDoc(ctx, s.remote.String())
	}
	fi, err := os.Stat(s.loc)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return s.discoverDoc(ctx, s.loc)
	}
	idx := filepath.Join(s.loc, "index.json")
	if _, err := os.Stat(idx); err == nil {
		return s.discoverDoc(ctx, idx)
	}
	matches, err := filepath.Glob(filepath.Join(s.loc, "*.json"))
	if err != nil {
		return nil, err
	}
	var runs []RunInfo
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return nil, err
		}
		var sn sniffDoc
		if json.Unmarshal(raw, &sn) != nil || sn.SchemaVersion == nil || sn.Run == nil {
			continue // not a bundle; ignore stray JSON files
		}
		runs = append(runs, runInfoFromMeta(*sn.Run, m))
	}
	return runs, nil
}

// discoverDoc reads one document that is either an index or a bundle.
func (s *BundleSource) discoverDoc(ctx context.Context, loc string) ([]RunInfo, error) {
	raw, err := s.read(ctx, loc)
	if err != nil {
		return nil, err
	}
	var sn sniffDoc
	if err := json.Unmarshal(raw, &sn); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", loc, err)
	}
	switch {
	case sn.Runs != nil:
		var idx indexDoc
		if err := json.Unmarshal(raw, &idx); err != nil {
			return nil, fmt.Errorf("%s: bad index: %w", loc, err)
		}
		runs := make([]RunInfo, 0, len(idx.Runs))
		for _, r := range idx.Runs {
			if r.ID == "" || r.File == "" {
				continue
			}
			where, err := resolveRelative(loc, r.File)
			if err != nil {
				return nil, err
			}
			runs = append(runs, RunInfo{ID: r.ID, Title: r.Title, CreatedAt: r.CreatedAt, Mode: r.Mode, Brain: r.Brain, Location: where})
		}
		return runs, nil
	case sn.SchemaVersion != nil && sn.Run != nil:
		info := runInfoFromMeta(*sn.Run, loc)
		// Keep the decoded bundle: the caller will almost certainly ask
		// for it next and it is already in memory.
		if b, err := decodeBundle(raw, loc); err == nil {
			s.bundles[info.ID] = b
		}
		return []RunInfo{info}, nil
	default:
		return nil, fmt.Errorf("%s is neither a run index nor a run bundle", loc)
	}
}

func runInfoFromMeta(m RunMeta, loc string) RunInfo {
	return RunInfo{ID: m.ID, Title: m.Title, CreatedAt: m.CreatedAt, Mode: m.Mode, Brain: m.Brain, Location: loc}
}

// Load implements Source.
func (s *BundleSource) Load(ctx context.Context, id string) (*Bundle, error) {
	runs, err := s.ListRuns(ctx)
	if err != nil {
		return nil, err
	}
	info, err := pickRun(runs, id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.bundles[info.ID]; ok {
		return b, nil
	}
	raw, err := s.read(ctx, info.Location)
	if err != nil {
		return nil, err
	}
	b, err := decodeBundle(raw, info.Location)
	if err != nil {
		return nil, err
	}
	s.bundles[info.ID] = b
	return b, nil
}

// pickRun finds a run by id (case-insensitive); empty id means newest.
func pickRun(runs []RunInfo, id string) (RunInfo, error) {
	if len(runs) == 0 {
		return RunInfo{}, errors.New("no runs available")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return runs[0], nil
	}
	for _, r := range runs {
		if strings.EqualFold(r.ID, id) {
			return r, nil
		}
	}
	ids := make([]string, len(runs))
	for i, r := range runs {
		ids[i] = r.ID
	}
	return RunInfo{}, fmt.Errorf("no run %q; available runs: %s", id, strings.Join(ids, ", "))
}

func decodeBundle(raw []byte, loc string) (*Bundle, error) {
	var b Bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("%s: decode bundle: %w", loc, err)
	}
	if b.SchemaVersion < 1 {
		return nil, fmt.Errorf("%s: not a run bundle (schema_version missing)", loc)
	}
	normalize(&b)
	return &b, nil
}

// normalize fills the derived fields a hand-written or older bundle may
// lack, so the tools can rely on them.
func normalize(b *Bundle) {
	byID := map[string]*AgentRecord{}
	for _, a := range b.Agents {
		byID[a.ID] = a
	}
	for _, a := range b.Agents {
		if len(a.Children) > 0 {
			return // the simulator already linked children
		}
	}
	for _, a := range b.Agents {
		if a.ParentID != nil {
			if p := byID[*a.ParentID]; p != nil {
				p.Children = append(p.Children, a.ID)
			}
		}
	}
}

func (s *BundleSource) read(ctx context.Context, loc string) ([]byte, error) {
	if !strings.HasPrefix(loc, "http://") && !strings.HasPrefix(loc, "https://") {
		f, err := os.Open(loc)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, maxDocBytes))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", loc, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: HTTP %d", loc, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDocBytes))
}

// resolveRelative resolves an index entry's file against the index's
// own location (directory for paths, base URL for URLs).
func resolveRelative(indexLoc, file string) (string, error) {
	if strings.HasPrefix(indexLoc, "http://") || strings.HasPrefix(indexLoc, "https://") {
		base, err := url.Parse(indexLoc)
		if err != nil {
			return "", err
		}
		ref, err := url.Parse(file)
		if err != nil {
			return "", fmt.Errorf("index entry %q: %w", file, err)
		}
		u := base.ResolveReference(ref)
		if u.Scheme != "http" && u.Scheme != "https" {
			return "", fmt.Errorf("index entry %q resolves to unsupported scheme %q", file, u.Scheme)
		}
		return u.String(), nil
	}
	if filepath.IsAbs(file) {
		return file, nil
	}
	return filepath.Join(filepath.Dir(indexLoc), filepath.FromSlash(file)), nil
}

// newer reports whether timestamp a is after b. RFC 3339 strings with
// the same layout sort lexically; parse when we can to be safe.
func newer(a, b string) bool {
	ta, ea := time.Parse(time.RFC3339Nano, a)
	tb, eb := time.Parse(time.RFC3339Nano, b)
	if ea == nil && eb == nil {
		return ta.After(tb)
	}
	return a > b
}
