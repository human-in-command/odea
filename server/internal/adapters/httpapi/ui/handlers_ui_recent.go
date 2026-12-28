package ui

import (
	"context"
	"net/http"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (h *Handler) handleUIRecent(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/recent", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		contextMode, err := h.reads().ContextModeParam(r)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		payload := h.buildUIRecentJSON(r.Context(), actor, r)
		h.filterRecentByContext(r.Context(), actor.UserID, &payload, contextMode)
		httpx.WriteJSON(w, http.StatusOK, payload)
	})
}

// silentThreadGroup groups the silent sessions of one thread.
type silentThreadGroup struct {
	threadID int64
	subject  string
	sessions []uiapp.UISilentCandidate
}

// clampSilentThreshold bounds the threshold_min parameter to [5, 1440].
func clampSilentThreshold(v int) int {
	if v < 5 {
		return 5
	}
	if v > 1440 {
		return 1440
	}
	return v
}

// loadSilentCandidates runs the silent-sessions query and applies the
// waiting-human skip and the silence threshold.
func (h *Handler) loadSilentCandidates(ctx context.Context, userID int64, now time.Time, thresholdMin int) ([]uiapp.UISilentCandidate, error) {
	if h.deps.UI == nil {
		return []uiapp.UISilentCandidate{}, nil
	}
	return h.deps.UI.ListSilentCandidates(ctx, userID, now, thresholdMin)
}

// groupSilentByThread groups the candidates per thread, sessions sorted by
// descending silence then id, groups by their most silent session then thread.
func groupSilentByThread(candidates []uiapp.UISilentCandidate) []*silentThreadGroup {
	byThread := make(map[int64]*silentThreadGroup)
	for _, c := range candidates {
		g, ok := byThread[c.ThreadID]
		if !ok {
			g = &silentThreadGroup{threadID: c.ThreadID, subject: c.Subject}
			byThread[c.ThreadID] = g
		}
		g.sessions = append(g.sessions, c)
	}
	groups := make([]*silentThreadGroup, 0, len(byThread))
	for _, g := range byThread {
		sort.Slice(g.sessions, func(i, j int) bool {
			if g.sessions[i].SilentMin != g.sessions[j].SilentMin {
				return g.sessions[i].SilentMin > g.sessions[j].SilentMin
			}
			return g.sessions[i].SessionID < g.sessions[j].SessionID
		})
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].sessions[0].SilentMin != groups[j].sessions[0].SilentMin {
			return groups[i].sessions[0].SilentMin > groups[j].sessions[0].SilentMin
		}
		return groups[i].threadID < groups[j].threadID
	})
	return groups
}

// silentSessionItem builds one session entry of a silent-thread group.
func silentSessionItem(c uiapp.UISilentCandidate, presMap map[int64]ports.SessionPresence, sessSpaces map[int64]domain.SpaceSet, now time.Time) silentSessionJSON {
	var lastMsg *string
	if c.LastMessageAt != nil {
		lastMsg = httpx.PtrOf(c.LastMessageAt.UTC().Format(time.RFC3339Nano))
	}
	var presence *string
	var pres *ports.SessionPresence
	if p, ok := presMap[c.SessionID]; ok {
		pres = &p
		if p.Presence != "" {
			presence = httpx.PtrOf(p.Presence)
		}
	}
	item := silentSessionJSON{
		Address:       c.Handle + "#" + c.Code,
		Code:          c.Code,
		Handle:        c.Handle,
		WorkState:     httpx.SessionWorkState(now, nil, pres),
		LastMessageAt: lastMsg,
		Presence:      presence,
		Role:          httpx.DerefStrPtr(c.Role),
		SessionID:     c.SessionID,
		SilentMin:     c.SilentMin,
	}
	item.SetSpaces(sessSpaces[c.SessionID])
	return item
}

func (h *Handler) handleUISilentSessions(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	thresholdMin := clampSilentThreshold(httpx.QueryInt(r, "threshold_min", 30))
	now := h.deps.Clock.Now().UTC()
	threadsOut := make([]silentThreadJSON, 0)
	totalSessions := 0

	candidates, err := h.loadSilentCandidates(r.Context(), actor.UserID, now, thresholdMin)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sessionIDSet := make(map[int64]struct{})
	for _, c := range candidates {
		sessionIDSet[c.SessionID] = struct{}{}
	}
	sessIDs := make([]int64, 0, len(sessionIDSet))
	for sid := range sessionIDSet {
		sessIDs = append(sessIDs, sid)
	}
	presMap := make(map[int64]ports.SessionPresence)
	if h.deps.Ephemeral != nil && len(sessIDs) > 0 {
		loaded, pErr := h.deps.Ephemeral.GetPresences(r.Context(), sessIDs)
		if pErr != nil {
			httpx.WriteError(w, r, h.deps.Logger, pErr)
			return
		}
		if loaded != nil {
			presMap = loaded
		}
	}
	sessSpaces, sessUnread := h.LoadSessionSpaces(r.Context(), actor.UserID, sessIDs)
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	unread.Add(sessUnread...)
	groups := groupSilentByThread(candidates)
	groupThreadIDs := make([]int64, 0, len(groups))
	for _, g := range groups {
		groupThreadIDs = append(groupThreadIDs, g.threadID)
	}
	threadContexts := h.reads().LoadThreadContexts(r.Context(), actor.UserID, groupThreadIDs)
	for _, c := range threadContexts {
		unread.Add(c.Unread...)
	}

	for _, g := range groups {
		sessItems := make([]silentSessionJSON, 0, len(g.sessions))
		for _, c := range g.sessions {
			sessItems = append(sessItems, silentSessionItem(c, presMap, sessSpaces, now))
			totalSessions++
		}
		thread := silentThreadJSON{Sessions: sessItems, Subject: g.subject, ThreadID: g.threadID}
		thread.SetSpaces(threadContexts[g.threadID].Spaces)
		threadsOut = append(threadsOut, thread)
	}

	// The work/personal context filter: the other context's threads and sessions leave.
	threadsOut, totalSessions = filterSilentThreadsByContext(threadsOut, contextMode)
	httpx.WriteJSON(w, http.StatusOK, silentSessionsResponse{Sessions: totalSessions, Threads: threadsOut, ThresholdMin: thresholdMin, Unread: unread.List()})
}

// silentSessionJSON is one silent session of a silent thread.
type silentSessionJSON struct {
	httpx.ForYouSpaces
	Address       string  `json:"address"`
	Code          string  `json:"code"`
	Handle        string  `json:"handle"`
	LastMessageAt *string `json:"last_message_at"`
	Presence      *string `json:"presence"`
	Role          string  `json:"role"`
	SessionID     int64   `json:"session_id"`
	SilentMin     int     `json:"silent_min"`
	// WorkState is what the session is doing, decided by the server (domain).
	WorkState domain.SessionWorkState `json:"work_state"`
}

// silentThreadJSON is a thread and its silent sessions.
type silentThreadJSON struct {
	httpx.ForYouSpaces
	Sessions []silentSessionJSON `json:"sessions"`
	Subject  string              `json:"subject"`
	ThreadID int64               `json:"thread_id"`
}

// silentSessionsResponse is the silent sessions list.
type silentSessionsResponse struct {
	Sessions     int                `json:"sessions"`
	Threads      []silentThreadJSON `json:"threads"`
	ThresholdMin int                `json:"threshold_min"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}
