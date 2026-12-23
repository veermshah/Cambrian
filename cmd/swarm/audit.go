package main

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/veermshah/cambrian/internal/db"
	"github.com/veermshah/cambrian/internal/runtime"
)

// auditStore appends every trade, paper or real, to a JSON-lines file
// before it reaches Postgres, so there is a plain, append-only record
// outside the database. It never records wallet keys.
type auditStore struct {
	runtime.SwarmStore
	mu sync.Mutex
	f  *os.File
}

func newAuditStore(inner runtime.SwarmStore, path string) (*auditStore, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &auditStore{SwarmStore: inner, f: f}, nil
}

func (a *auditStore) LogTrade(ctx context.Context, t db.Trade) error {
	line, err := json.Marshal(struct {
		LoggedAt time.Time `json:"logged_at"`
		Trade    db.Trade  `json:"trade"`
	}{time.Now().UTC(), t})
	if err == nil {
		a.mu.Lock()
		_, _ = a.f.Write(append(line, '\n'))
		_ = a.f.Sync()
		a.mu.Unlock()
	}
	return a.SwarmStore.LogTrade(ctx, t)
}

func (a *auditStore) Close() error { return a.f.Close() }

// SaveTaskState and LastStrategistAt pass through to the wrapped store:
// embedding the SwarmStore interface alone would hide them, and agents
// would silently lose their positions at every restart.
func (a *auditStore) SaveTaskState(ctx context.Context, agentID string, state json.RawMessage, equityUSD, capitalUSD float64) error {
	if s, ok := a.SwarmStore.(runtime.StateStore); ok {
		return s.SaveTaskState(ctx, agentID, state, equityUSD, capitalUSD)
	}
	return nil
}

func (a *auditStore) LastStrategistAt(ctx context.Context, agentID string) (time.Time, error) {
	if s, ok := a.SwarmStore.(interface {
		LastStrategistAt(context.Context, string) (time.Time, error)
	}); ok {
		return s.LastStrategistAt(ctx, agentID)
	}
	return time.Time{}, nil
}
