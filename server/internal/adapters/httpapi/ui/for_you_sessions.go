package ui

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

const (
	forYouContextSessionsMax = 50
)

// ForYouCompactionJSON is an open compaction request of a session of the
// viewer. Fields follow the sorted JSON names, the order the former map encoder
// used.
type ForYouCompactionJSON struct {
	httpx.ForYouSpaces
	httpx.ForYouItemContext
	Handle      string                   `json:"handle"`
	HumanLine   *string                  `json:"human_line"`
	ID          int64                    `json:"id"`
	Metrics     httpx.SessionMetricsView `json:"metrics"`
	RequestedOn string                   `json:"requested_on"`
	Requester   *string                  `json:"requester"`
	SessionCode string                   `json:"session_code"`
	SessionRole *string                  `json:"session_role"`
	State       domain.ActionState       `json:"state"`
	Type        string                   `json:"type"`
	Why         *string                  `json:"why"`

	session int64
}

func (c *ForYouCompactionJSON) SpacedSessionID() int64 { return c.session }

// ForYouContextSessionJSON is an active session whose context window is
// measured, in the fullest-first list.
type ForYouContextSessionJSON struct {
	httpx.ForYouSpaces
	AgentType           string                   `json:"agent_type"`
	Code                string                   `json:"code"`
	CompactionRequested *int64                   `json:"compaction_requested"`
	Handle              string                   `json:"handle"`
	Metrics             httpx.SessionMetricsView `json:"metrics"`
	Repo                *string                  `json:"repo"`
	Role                *string                  `json:"role"`
	SessionID           int64                    `json:"session_id"`
}

func (c *ForYouContextSessionJSON) SpacedSessionID() int64 { return c.SessionID }

// ForYouSessionCards loads open compaction requests and context-measured
// sessions for userID while reading installation declared models at most once.
func (h *Handler) ForYouSessionCards(ctx context.Context, userID int64, now time.Time) ([]ForYouCompactionJSON, []ForYouContextSessionJSON) {
	cards := h.loadSessionCardsData(ctx, userID)
	mids := make([]int64, 0, len(cards.Compactions)+len(cards.ContextSessions))
	for _, r := range cards.Compactions {
		mids = append(mids, r.Measure.MachineID)
	}
	for _, r := range cards.ContextSessions {
		mids = append(mids, r.Measure.MachineID)
	}
	var declared map[httpx.MachineToolKey][]httpx.DeclaredModelWindow
	if cards.DeclaredModelsRead {
		declared = declaredModelsFrom(cards.DeclaredModels)
	} else {
		declared = h.declaredModelsOf(ctx, httpx.DedupePositiveIDsHTTP(mids))
	}
	compactions, bySession := buildForYouCompactions(now, cards.Compactions, declared)
	contextSessions := buildForYouContextSessions(now, cards.ContextSessions, declared, bySession)
	return compactions, contextSessions
}

func buildForYouCompactions(now time.Time, list []uiports.UIForYouCompactionRow, declared map[httpx.MachineToolKey][]httpx.DeclaredModelWindow) ([]ForYouCompactionJSON, map[int64]int64) {
	out := make([]ForYouCompactionJSON, 0)
	bySession := make(map[int64]int64)
	for _, cr := range list {
		bySession[cr.SessionID] = cr.ActionID
		why, humanLine := compactionNotes(cr.ParametersRaw)
		out = append(out, ForYouCompactionJSON{
			Handle:      cr.Handle,
			HumanLine:   humanLine,
			ID:          cr.ActionID,
			Metrics:     sessionMeasureView(now, cr.Measure, cr.Measure.ContextUsed, declared),
			RequestedOn: cr.RequestedAt.UTC().Format(time.RFC3339Nano),
			Requester:   httpx.OptionalString(cr.RequesterHandle),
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

func sessionMeasureView(now time.Time, m uiports.UIForYouSessionMeasure, used *int, declared map[httpx.MachineToolKey][]httpx.DeclaredModelWindow) httpx.SessionMetricsView {
	return httpx.BuildSessionMetricsView(now, httpx.SessionMetricsInput{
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
		DeclaredModels: httpx.LookupDeclaredModelsForSession(declared, m.MachineID, m.AgentType),
	})
}

func (h *Handler) loadSessionCardsData(ctx context.Context, userID int64) uiports.UIForYouSessionCardsData {
	if h.deps.UI == nil {
		return uiports.UIForYouSessionCardsData{}
	}
	data, err := h.deps.UI.ListForYouSessionCards(ctx, userID)
	if err != nil {
		return uiports.UIForYouSessionCardsData{}
	}
	return data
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

func (h *Handler) declaredModelsOf(ctx context.Context, machineIDs []int64) map[httpx.MachineToolKey][]httpx.DeclaredModelWindow {
	return h.reads().LoadInstallationDeclaredModels(ctx, machineIDs)
}

func declaredModelsFrom(rows []uiports.UIOverviewDeclaredModelsRow) map[httpx.MachineToolKey][]httpx.DeclaredModelWindow {
	out := make(map[httpx.MachineToolKey][]httpx.DeclaredModelWindow)
	for _, row := range rows {
		if parsed := httpx.ParseDeclaredModelsJSON(row.ModelsRaw); len(parsed) > 0 {
			out[httpx.MachineToolKey{MachineID: row.MachineID, Tool: row.Tool}] = parsed
		}
	}
	return out
}

func buildForYouContextSessions(now time.Time, list []uiports.UIForYouContextSessionRow, declared map[httpx.MachineToolKey][]httpx.DeclaredModelWindow, compactionBySession map[int64]int64) []ForYouContextSessionJSON {
	out := make([]ForYouContextSessionJSON, 0)
	type scored struct {
		pct, ctxUsed int
		card         ForYouContextSessionJSON
	}
	cards := make([]scored, 0, len(list))
	for _, cr := range list {
		used := cr.ContextUsed
		metrics := sessionMeasureView(now, cr.Measure, &used, declared)
		if metrics == nil {
			continue
		}
		pct := metrics.MetricsPercent()
		if pct == nil {
			continue
		}
		card := ForYouContextSessionJSON{
			AgentType: cr.Measure.AgentType,
			Code:      cr.SessionCode,
			Handle:    cr.Handle,
			Metrics:   metrics,
			Repo:      httpx.OptionalString(cr.Repo),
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
