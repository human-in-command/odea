package httpapi

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const (
	forYouContextSessionsMax = 50
)

// forYouCompactionJSON is an open compaction request of a session of the
// viewer. Fields follow the sorted JSON names, the order the former map encoder
// used.
type forYouCompactionJSON struct {
	forYouSpaces
	Handle      string             `json:"handle"`
	HumanLine   *string            `json:"human_line"`
	ID          int64              `json:"id"`
	Metrics     sessionMetricsView `json:"metrics"`
	RequestedOn string             `json:"requested_on"`
	Requester   *string            `json:"requester"`
	SessionCode string             `json:"session_code"`
	SessionRole *string            `json:"session_role"`
	State       domain.ActionState `json:"state"`
	Type        string             `json:"type"`
	Why         *string            `json:"why"`

	session int64
}

func (c *forYouCompactionJSON) sessionID() int64 { return c.session }

// forYouContextSessionJSON is an active session whose context window is
// measured, in the fullest-first list.
type forYouContextSessionJSON struct {
	forYouSpaces
	AgentType           string             `json:"agent_type"`
	Code                string             `json:"code"`
	CompactionRequested *int64             `json:"compaction_requested"`
	Handle              string             `json:"handle"`
	Metrics             sessionMetricsView `json:"metrics"`
	Repo                *string            `json:"repo"`
	Role                *string            `json:"role"`
	SessionID           int64              `json:"session_id"`
}

func (c *forYouContextSessionJSON) sessionID() int64 { return c.SessionID }

// forYouSessionCards loads open compaction requests and context-measured
// sessions for userID while reading installation declared models at most once.
func (rt *Router) forYouSessionCards(ctx context.Context, userID int64, now time.Time) ([]forYouCompactionJSON, []forYouContextSessionJSON) {
	compRows := rt.loadCompactionRows(ctx, userID)
	ctxRows := rt.loadContextSessionRows(ctx, userID)
	mids := make([]int64, 0, len(compRows)+len(ctxRows))
	for _, r := range compRows {
		mids = append(mids, r.Measure.MachineID)
	}
	for _, r := range ctxRows {
		mids = append(mids, r.Measure.MachineID)
	}
	declared := rt.declaredModelsOf(ctx, dedupePositiveIDsHTTP(mids))
	compactions, bySession := buildForYouCompactions(now, compRows, declared)
	contextSessions := buildForYouContextSessions(now, ctxRows, declared, bySession)
	return compactions, contextSessions
}

func buildForYouCompactions(now time.Time, list []ports.UIForYouCompactionRow, declared map[machineToolKey][]DeclaredModelWindow) ([]forYouCompactionJSON, map[int64]int64) {
	out := make([]forYouCompactionJSON, 0)
	bySession := make(map[int64]int64)
	for _, cr := range list {
		bySession[cr.SessionID] = cr.ActionID
		why, humanLine := compactionNotes(cr.ParametersRaw)
		out = append(out, forYouCompactionJSON{
			Handle:      cr.Handle,
			HumanLine:   humanLine,
			ID:          cr.ActionID,
			Metrics:     sessionMeasureView(now, cr.Measure, cr.Measure.ContextUsed, declared),
			RequestedOn: cr.RequestedAt.UTC().Format(time.RFC3339Nano),
			Requester:   optionalString(cr.RequesterHandle),
			SessionCode: cr.SessionCode,
			SessionRole: cr.SessionRole,
			State:       cr.ActionState,
			Type:        cr.ActionType,
			Why:         why,
			session:     cr.SessionID,
		})
	}
	return out, bySession
}

func sessionMeasureView(now time.Time, m ports.UIForYouSessionMeasure, used *int, declared map[machineToolKey][]DeclaredModelWindow) sessionMetricsView {
	return buildSessionMetricsView(now, SessionMetricsInput{
		Model:          m.Model,
		AgentType:      m.AgentType,
		ContextUsed:    used,
		ContextMax:     m.ContextMax,
		Nature:         m.Nature,
		State:          m.MetricState,
		Reason:         m.Reason,
		MeasuredAt:     m.MeasuredAt,
		MeasuredFor:    m.MeasuredFor,
		LastSeenAt:     &m.LastSeenAt,
		DeclaredModels: lookupDeclaredModelsForSession(declared, m.MachineID, m.AgentType),
	})
}

func (rt *Router) loadCompactionRows(ctx context.Context, userID int64) []ports.UIForYouCompactionRow {
	if rt.deps.UI == nil {
		return nil
	}
	list, err := rt.deps.UI.ListForYouCompactions(ctx, userID)
	if err != nil {
		return nil
	}
	return list
}

func decodeNonEmptyJSONString(raw json.RawMessage) *string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	v := strings.TrimSpace(s)
	if v == "" {
		return nil
	}
	return &v
}

// compactionNotes reads why a compaction was asked and its human line from the
// action parameters.
func compactionNotes(paramsRaw []byte) (why, humanLine *string) {
	if len(paramsRaw) == 0 {
		return nil, nil
	}
	var p map[string]json.RawMessage
	if json.Unmarshal(paramsRaw, &p) != nil {
		return nil, nil
	}
	for _, k := range []string{"why", "reason"} {
		if why = decodeNonEmptyJSONString(p[k]); why != nil {
			break
		}
	}
	humanLine = decodeNonEmptyJSONString(p["human_line"])
	return why, humanLine
}

func machineIDsOf[T any](rows []T, id func(T) int64) []int64 {
	seen := make(map[int64]struct{}, len(rows))
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		if mid := id(r); mid != 0 {
			if _, dup := seen[mid]; !dup {
				seen[mid] = struct{}{}
				out = append(out, mid)
			}
		}
	}
	return out
}

func (rt *Router) declaredModelsOf(ctx context.Context, machineIDs []int64) map[machineToolKey][]DeclaredModelWindow {
	return rt.loadInstallationDeclaredModels(ctx, machineIDs)
}

func buildForYouContextSessions(now time.Time, list []ports.UIForYouContextSessionRow, declared map[machineToolKey][]DeclaredModelWindow, compactionBySession map[int64]int64) []forYouContextSessionJSON {
	out := make([]forYouContextSessionJSON, 0)
	type scored struct {
		pct, ctxUsed int
		card         forYouContextSessionJSON
	}
	cards := make([]scored, 0, len(list))
	for _, cr := range list {
		used := cr.ContextUsed
		metrics := sessionMeasureView(now, cr.Measure, &used, declared)
		if metrics == nil {
			continue
		}
		pct := metrics.metricsPercent()
		if pct == nil {
			continue
		}
		card := forYouContextSessionJSON{
			AgentType: cr.Measure.AgentType,
			Code:      cr.SessionCode,
			Handle:    cr.Handle,
			Metrics:   metrics,
			Repo:      optionalString(cr.Repo),
			Role:      cr.SessionRole,
			SessionID: cr.SessionID,
		}
		if cid, ok := compactionBySession[cr.SessionID]; ok {
			card.CompactionRequested = &cid
		}
		cards = append(cards, scored{pct: *pct, ctxUsed: cr.ContextUsed, card: card})
	}
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].pct != cards[j].pct {
			return cards[i].pct > cards[j].pct
		}
		return cards[i].ctxUsed > cards[j].ctxUsed
	})
	for i := 0; i < len(cards) && i < forYouContextSessionsMax; i++ {
		out = append(out, cards[i].card)
	}
	return out
}

func (rt *Router) loadContextSessionRows(ctx context.Context, userID int64) []ports.UIForYouContextSessionRow {
	if rt.deps.UI == nil {
		return nil
	}
	list, err := rt.deps.UI.ListForYouContextSessions(ctx, userID)
	if err != nil {
		return nil
	}
	return list
}
