package mcpserver

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// runView indexes one Bundle for the tools. Building it is cheap
// (a few thousand rows), so tools build one per call rather than
// sharing mutable state.
type runView struct {
	b         *Bundle
	byID      map[string]*AgentRecord
	children  map[string][]string // includes crossover second parents
	decisions map[string][]DecisionRecord
	lessons   map[string][]Lesson
	events    map[string][]RunEvent
	birthProp map[string]*ProposalRecord
	lastEpoch int
}

func newRunView(b *Bundle) *runView {
	v := &runView{
		b:         b,
		byID:      make(map[string]*AgentRecord, len(b.Agents)),
		children:  map[string][]string{},
		decisions: map[string][]DecisionRecord{},
		lessons:   map[string][]Lesson{},
		events:    map[string][]RunEvent{},
		birthProp: map[string]*ProposalRecord{},
	}
	for _, a := range b.Agents {
		v.byID[a.ID] = a
	}
	for _, a := range b.Agents {
		if a.ParentID != nil {
			v.children[*a.ParentID] = appendUnique(v.children[*a.ParentID], a.ID)
		}
		if a.SecondParentID != nil {
			v.children[*a.SecondParentID] = appendUnique(v.children[*a.SecondParentID], a.ID)
		}
	}
	for _, d := range b.Decisions {
		v.decisions[d.AgentID] = append(v.decisions[d.AgentID], d)
	}
	for _, l := range b.Lessons {
		v.lessons[l.AgentID] = append(v.lessons[l.AgentID], l)
	}
	for _, e := range b.Events {
		if e.AgentID != nil {
			v.events[*e.AgentID] = append(v.events[*e.AgentID], e)
		}
	}
	for i := range b.Proposals {
		p := &b.Proposals[i]
		if p.ChildID != nil {
			v.birthProp[*p.ChildID] = p
		}
	}
	for _, e := range b.Epochs {
		if e.Epoch > v.lastEpoch {
			v.lastEpoch = e.Epoch
		}
	}
	if v.lastEpoch == 0 {
		v.lastEpoch = b.Run.EpochCount
	}
	return v
}

func appendUnique(xs []string, x string) []string {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

// name returns "Pikaia serena (ag-006)" for an id, or the bare id when
// the agent is unknown.
func (v *runView) name(id string) string {
	if a := v.byID[id]; a != nil {
		return fmt.Sprintf("%s (%s)", a.Name, a.ID)
	}
	return id
}

func (v *runView) shortName(id string) string {
	if a := v.byID[id]; a != nil {
		return a.Name
	}
	return id
}

// resolve finds an agent by id or name. Names match case-insensitively,
// then by unique prefix or substring, then by edit distance so a typo
// like "pikia serena" still lands. Ambiguity is an error that lists the
// candidates, so the model can retry precisely.
func (v *runView) resolve(query string) (*AgentRecord, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("agent is required (an id like ag-006 or a name like %q)", v.exampleName())
	}
	if a := v.byID[q]; a != nil {
		return a, nil
	}
	nq := normName(q)
	switch nq {
	case "best", "top", "best agent", "top agent", "leader":
		if best := v.bestAgent(); best != nil {
			return best, nil
		}
	}
	for _, a := range v.b.Agents {
		if strings.EqualFold(a.ID, q) || normName(a.Name) == nq {
			return a, nil
		}
	}
	// Bare number: "6" or "006" means ag-006.
	if isDigits(nq) {
		for _, a := range v.b.Agents {
			if strings.TrimLeft(strings.TrimPrefix(a.ID, "ag-"), "0") == strings.TrimLeft(nq, "0") {
				return a, nil
			}
		}
	}
	pick := func(match func(n string) bool) []*AgentRecord {
		var out []*AgentRecord
		for _, a := range v.b.Agents {
			if match(normName(a.Name)) {
				out = append(out, a)
			}
		}
		return out
	}
	tiers := []func(string) bool{
		func(n string) bool { return strings.HasPrefix(n, nq) },
		func(n string) bool { return strings.Contains(n, nq) },
		func(n string) bool { // every query word starts some name word
			for _, w := range strings.Fields(nq) {
				ok := false
				for _, nw := range strings.Fields(n) {
					if strings.HasPrefix(nw, w) {
						ok = true
						break
					}
				}
				if !ok {
					return false
				}
			}
			return true
		},
	}
	for _, t := range tiers {
		switch m := pick(t); len(m) {
		case 0:
			continue
		case 1:
			return m[0], nil
		default:
			return nil, v.ambiguous(query, m)
		}
	}
	// Typos: closest names by edit distance, allowing roughly one edit
	// per four characters.
	best, bestD := []*AgentRecord(nil), 1<<30
	for _, a := range v.b.Agents {
		d := levenshtein(nq, normName(a.Name))
		switch {
		case d < bestD:
			best, bestD = []*AgentRecord{a}, d
		case d == bestD:
			best = append(best, a)
		}
	}
	if len(best) > 0 && bestD <= max(1, len(nq)/4) {
		if len(best) == 1 {
			return best[0], nil
		}
		return nil, v.ambiguous(query, best)
	}
	return nil, fmt.Errorf("no agent matches %q in run %s; try leaderboard to list agents", query, v.b.Run.ID)
}

func (v *runView) ambiguous(query string, m []*AgentRecord) error {
	sort.Slice(m, func(i, j int) bool { return m[i].ID < m[j].ID })
	parts := make([]string, 0, len(m))
	for _, a := range m {
		parts = append(parts, fmt.Sprintf("%s (%s, %s)", a.Name, a.ID, a.Status))
	}
	return fmt.Errorf("%q matches %d agents: %s; pass a full name or id", query, len(m), strings.Join(parts, ", "))
}

func (v *runView) exampleName() string {
	if len(v.b.Agents) > 0 {
		return v.b.Agents[0].Name
	}
	return "Pikaia serena"
}

func normName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// epoch returns the epoch record for n, if present.
func (v *runView) epoch(n int) *EpochRecord {
	for i := range v.b.Epochs {
		if v.b.Epochs[i].Epoch == n {
			return &v.b.Epochs[i]
		}
	}
	return nil
}

// bestAgent is the top agent by net P&L, dead or alive.
func (v *runView) bestAgent() *AgentRecord {
	var best *AgentRecord
	for _, a := range v.b.Agents {
		if best == nil || a.NetPnLUSD > best.NetPnLUSD {
			best = a
		}
	}
	return best
}
