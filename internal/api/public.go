package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// PublicLive is the unauthenticated feed the showcase site polls when a
// live swarm is running. It holds only what the site shows: no wallet
// addresses, keys, prompts or configs.
type PublicLive struct {
	Network     string        `json:"network"`
	PaperOnly   bool          `json:"paper_only"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Totals      PublicTotals  `json:"totals"`
	Leaderboard []PublicAgent `json:"leaderboard"`
	Deaths      []PublicDeath `json:"recent_deaths"`
	Equity      []EquityPoint `json:"equity_curve"`

	// Schedule and history, when the store tracks them.
	CadenceSeconds   int              `json:"epoch_cadence_seconds"`
	NextEpochAt      *time.Time       `json:"next_epoch_at,omitempty"`
	PaperNotionalUSD float64          `json:"paper_notional_usd"`
	Brain            PublicBrain      `json:"brain"`
	Epochs           []PublicEpoch    `json:"epochs"`
	Tree             []PublicTreeNode `json:"tree"`
	Trades           []PublicTrade    `json:"recent_trades"`
}

// PublicBrain says which parts of the live swarm Claude is running.
type PublicBrain struct {
	Strategists bool `json:"strategists"`
	Reviews     bool `json:"reviews"`
}

// PublicEpoch is one settled epoch.
type PublicEpoch struct {
	Number int       `json:"number"`
	At     time.Time `json:"at"`
	Alive  int       `json:"alive"`
	Born   int       `json:"born"`
	Died   int       `json:"died"`
	NetUSD float64   `json:"net_usd"`
}

// PublicTreeNode is one agent, living or dead, in the family tree.
type PublicTreeNode struct {
	ID             string     `json:"id"`
	ParentID       string     `json:"parent_id,omitempty"`
	SecondParentID string     `json:"second_parent_id,omitempty"`
	Name           string     `json:"name"`
	TaskType       string     `json:"task_type"`
	Chain          string     `json:"chain"`
	NodeClass      string     `json:"node_class"`
	Status         string     `json:"status"`
	Generation     int        `json:"generation"`
	NetPnLUSD      float64    `json:"net_pnl_usd"`
	BornAt         time.Time  `json:"born_at"`
	DiedAt         *time.Time `json:"died_at,omitempty"`
	Cause          string     `json:"cause_of_death,omitempty"`
}

// PublicTrade is one recent paper trade.
type PublicTrade struct {
	AgentName string    `json:"agent_name"`
	TaskType  string    `json:"task_type"`
	Chain     string    `json:"chain"`
	Kind      string    `json:"kind"`
	Venue     string    `json:"venue"`
	Pair      string    `json:"pair"`
	AmountUSD float64   `json:"amount_usd"`
	PnLUSD    float64   `json:"pnl_usd"`
	At        time.Time `json:"at"`
}

// PublicHistory is what the public feed adds on top of the dashboard
// endpoints.
type PublicHistory struct {
	// ScheduleAnchor is when the last epoch started, or when the first
	// ledger opened if there has been none. Zero when neither happened.
	ScheduleAnchor time.Time
	MonthSpendUSD  float64
	Epochs         []PublicEpoch // oldest first
	Tree           []PublicTreeNode
	Trades         []PublicTrade // newest first
}

// publicHistoryStore is the optional Store surface behind it.
type publicHistoryStore interface {
	PublicHistory(ctx context.Context) (PublicHistory, error)
}

type PublicTotals struct {
	Agents      int     `json:"agents"`
	Alive       int     `json:"alive"`
	Dead        int     `json:"dead"`
	Funded      int     `json:"funded"`
	Shadow      int     `json:"shadow"`
	NetPnLUSD   float64 `json:"net_pnl_usd"`
	LLMSpendUSD float64 `json:"llm_spend_month_usd"`
}

type PublicAgent struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	TaskType    string  `json:"task_type"`
	Chain       string  `json:"chain"`
	Model       string  `json:"model"`
	NodeClass   string  `json:"node_class"`
	Status      string  `json:"status"`
	Generation  int     `json:"generation"`
	NetPnLUSD   float64 `json:"net_pnl_usd"`
	TotalTrades int     `json:"total_trades"`
}

type PublicDeath struct {
	AgentName string    `json:"agent_name"`
	Lifespan  int       `json:"lifespan_epochs"`
	NetPnLUSD float64   `json:"net_pnl_usd"`
	Category  string    `json:"category,omitempty"`
	Lesson    string    `json:"lesson"`
	At        time.Time `json:"at"`
}

const publicLeaderboardSize = 25

func (s *Server) getPublicLive(c *gin.Context) {
	ctx := c.Request.Context()
	agents, err := s.cfg.Store.ListAgents(ctx, ListAgentsOpts{})
	if err != nil {
		respondError(c, err)
		return
	}
	snap, err := s.cfg.Store.GetDashboardSnapshot(ctx)
	if err != nil {
		respondError(c, err)
		return
	}
	pms, err := s.cfg.Store.ListPostmortems(ctx, 5)
	if err != nil {
		respondError(c, err)
		return
	}
	out := PublicLive{
		Network:   s.cfg.Network,
		PaperOnly: s.cfg.Network != "mainnet",
		UpdatedAt: time.Now().UTC(),
		Equity:    snap.EquityCurve,
		Totals: PublicTotals{
			LLMSpendUSD: snap.MonthlySpendUSD,
		},
		Leaderboard: []PublicAgent{},
		Deaths:      []PublicDeath{},

		CadenceSeconds:   int(s.cfg.EpochCadence.Seconds()),
		PaperNotionalUSD: s.cfg.PaperNotionalUSD,
		Brain:            PublicBrain{Strategists: s.cfg.LLMStrategists, Reviews: s.cfg.LLMReviews},
		Epochs:           []PublicEpoch{},
		Tree:             []PublicTreeNode{},
		Trades:           []PublicTrade{},
	}
	if hs, ok := s.cfg.Store.(publicHistoryStore); ok {
		h, err := hs.PublicHistory(ctx)
		if err != nil {
			respondError(c, err)
			return
		}
		if !h.ScheduleAnchor.IsZero() && s.cfg.EpochCadence > 0 {
			next := h.ScheduleAnchor.Add(s.cfg.EpochCadence).UTC()
			out.NextEpochAt = &next
		}
		out.Totals.LLMSpendUSD = h.MonthSpendUSD
		out.Epochs = append(out.Epochs, h.Epochs...)
		out.Tree = append(out.Tree, h.Tree...)
		out.Trades = append(out.Trades, h.Trades...)
	}
	for _, a := range agents {
		// The root treasury rows are capital pools, not agents.
		if strings.HasPrefix(a.Name, "root_treasury_") {
			continue
		}
		out.Totals.Agents++
		if a.Status == "dead" {
			out.Totals.Dead++
		} else {
			out.Totals.Alive++
			switch a.NodeClass {
			case "funded":
				out.Totals.Funded++
			case "shadow":
				out.Totals.Shadow++
			}
		}
		out.Totals.NetPnLUSD += a.TotalPnLUSD
		out.Leaderboard = append(out.Leaderboard, PublicAgent{
			ID: a.ID, Name: a.Name, TaskType: a.TaskType, Chain: a.Chain, Model: a.StrategyModel,
			NodeClass: a.NodeClass, Status: a.Status, Generation: a.Generation,
			NetPnLUSD: a.TotalPnLUSD, TotalTrades: a.TotalTrades,
		})
	}
	sort.SliceStable(out.Leaderboard, func(i, j int) bool {
		return out.Leaderboard[i].NetPnLUSD > out.Leaderboard[j].NetPnLUSD
	})
	if len(out.Leaderboard) > publicLeaderboardSize {
		out.Leaderboard = out.Leaderboard[:publicLeaderboardSize]
	}
	for _, p := range pms {
		out.Deaths = append(out.Deaths, PublicDeath{
			AgentName: p.AgentName, Lifespan: p.LifespanEpochs, NetPnLUSD: p.TotalPnLUSD,
			Category: p.FailureCategory, Lesson: p.LessonsSummary, At: p.CreatedAt,
		})
	}
	c.Header("Cache-Control", "public, max-age=15")
	c.JSON(http.StatusOK, out)
}

// publicCORS lets any origin read the public feed. It is GET-only and
// carries no credentials, so a wildcard origin is safe.
func publicCORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
