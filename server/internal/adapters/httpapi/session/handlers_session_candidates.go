package session

import (
	"context"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// candidateSessionItem is an open session that can join a thread.
type candidateSessionItem struct {
	httpx.ForYouSpaces
	Address     string  `json:"address"`
	AgentType   string  `json:"agent_type"`
	DisplayName string  `json:"display_name"`
	Handle      string  `json:"handle"`
	Machine     string  `json:"machine"`
	Model       *string `json:"model"`
	Name        string  `json:"name"`
	Ref         string  `json:"ref"`
	Repo        string  `json:"repo"`
	SessionCode string  `json:"session_code"`
	SessionID   int64   `json:"session_id"`
	SessionRole *string `json:"session_role"`
	WarningCode *string `json:"warning_code"`
}

// candidateAgentItem is an agent with no open session that can join a thread.
// session_id and warning are null: it has neither.
type candidateAgentItem struct {
	httpx.ForYouSpaces
	Address         string  `json:"address"`
	AgentType       string  `json:"agent_type"`
	Handle          string  `json:"handle"`
	LastSeenAt      string  `json:"last_seen_at"`
	Machine         string  `json:"machine"`
	Name            string  `json:"name"`
	Ref             string  `json:"ref"`
	Repo            string  `json:"repo"`
	SessionID       *int64  `json:"session_id"`
	UnavailableCode *string `json:"unavailable_code"`
	WarningCode     *string `json:"warning_code"`
}

// candidatesResponse is the thread candidates; thread_id is present only for a
// given thread.
type candidatesResponse struct {
	Agents   []candidateAgentItem   `json:"agents"`
	Sessions []candidateSessionItem `json:"sessions"`
	ThreadID int64                  `json:"thread_id,omitempty"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

func (h *Handler) handleUICandidatesParity(w http.ResponseWriter, r *http.Request) {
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
	var threadID int64
	if raw := r.PathValue("thread_id"); raw != "" {
		threadID, err = httpx.ParsePositiveID(raw, "thread_id")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	now := h.deps.Clock.Now().UTC()
	sessionsOut, sessUnread := h.buildCandidateSessionItems(r.Context(), actor.UserID, threadID, now)
	agentsOut, agentsUnread := h.buildCandidateAgentItems(r.Context(), actor.UserID, threadID)
	// agents and sessions read the same project index: one failed read is named once
	unread := sessionapp.NewUnreadParts(h.deps.Logger)
	unread.Add(agentsUnread...)
	unread.Add(sessUnread...)
	httpx.WriteJSON(w, http.StatusOK, candidatesResponse{
		Agents:   httpx.KeepContextItems(agentsOut, contextMode),
		Sessions: httpx.KeepContextItems(sessionsOut, contextMode),
		ThreadID: threadID,
		Unread:   unread.List(),
	})
}

func (h *Handler) buildCandidateSessionItems(ctx context.Context, ownerUserID, threadID int64, now time.Time) ([]candidateSessionItem, []apiv3.UnreadPart) {
	if h.deps.Sessions == nil {
		return make([]candidateSessionItem, 0), nil
	}
	rows, err := h.deps.Sessions.ListCandidateOpenSessions(ctx, ownerUserID, threadID)
	if err != nil {
		return make([]candidateSessionItem, 0), nil
	}
	sessionsOut := make([]candidateSessionItem, 0, len(rows))
	sessionIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		handle := row.AgentName + "@" + row.MachineName
		dName := row.Role
		if dName == "" {
			dName = row.Code
		}
		addr := handle
		if row.Role != "" {
			addr = handle + " « " + row.Role + " »"
		}
		hasDeliverer := row.Deliverer != nil && strings.TrimSpace(*row.Deliverer) != "" && row.HeartbeatAt != nil && now.Sub(*row.HeartbeatAt) <= domain.ConnectorPulseWindow
		warningCode := httpx.SessionWarningCodePtr(domain.SessionWarningInput{
			Owned:        true,
			Hibernated:   row.Hibernated,
			HasDeliverer: hasDeliverer,
		})
		sessionIDs = append(sessionIDs, row.ID)
		sessionsOut = append(sessionsOut, candidateSessionItem{
			Address: addr, AgentType: row.AgentType, DisplayName: dName, Handle: handle,
			Machine: row.MachineName, Model: row.Model, Name: row.AgentName, Ref: handle + "#" + row.Code,
			Repo: row.Repo, SessionCode: row.Code, SessionID: row.ID, SessionRole: httpx.NullableStrPtr(row.Role),
			WarningCode: warningCode,
		})
	}
	var unread []apiv3.UnreadPart
	if len(sessionIDs) > 0 {
		sessSpaces, sessUnread := h.deps.LoadSessionSpaces(ctx, ownerUserID, sessionIDs)
		unread = sessUnread
		for i := range sessionsOut {
			sessionsOut[i].SetSpaces(sessSpaces[sessionsOut[i].SessionID])
		}
	}
	return sessionsOut, unread
}

func (h *Handler) buildCandidateAgentItems(ctx context.Context, ownerUserID, threadID int64) ([]candidateAgentItem, []apiv3.UnreadPart) {
	if h.deps.Sessions == nil {
		return make([]candidateAgentItem, 0), nil
	}
	var canSpawn func(int64, string) bool
	if h.deps.CanSpawnToolOnMachine != nil {
		canSpawn = h.deps.CanSpawnToolOnMachine(ctx, ownerUserID)
	}
	rows, err := h.deps.Sessions.ListCandidateIdleAgents(ctx, ownerUserID, threadID)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.ErrorContext(ctx, "load candidate agents failed", "error", err, "user_id", ownerUserID, "thread_id", threadID)
		}
		return make([]candidateAgentItem, 0), nil
	}
	agentsOut := make([]candidateAgentItem, 0, len(rows))
	for _, row := range rows {
		handle := row.AgentName + "@" + row.MachineName
		var unavailableCode *string
		if canSpawn == nil || !canSpawn(row.MachineID, row.AgentType) {
			unavailableCode = httpx.PtrOf(string(domain.NoticeNoOpenOrSpawn))
		}
		agentsOut = append(agentsOut, candidateAgentItem{
			Address: handle, AgentType: row.AgentType, Handle: handle,
			LastSeenAt: row.LastSeenAt.UTC().Format(time.RFC3339Nano), Machine: row.MachineName,
			Name: row.AgentName, Ref: handle, Repo: row.Repo, UnavailableCode: unavailableCode,
		})
	}
	var unread []apiv3.UnreadPart
	if len(agentsOut) > 0 {
		unread = h.attachCandidateAgentSpaces(ctx, ownerUserID, agentsOut)
	}
	return agentsOut, unread
}

// attachCandidateAgentSpaces gives each agent its spaces. An unreadable project index marks
// every agent unreadable (hidden under a space filter) and is named in the returned parts.
func (h *Handler) attachCandidateAgentSpaces(ctx context.Context, ownerUserID int64, agentsOut []candidateAgentItem) []apiv3.UnreadPart {
	idx, err := h.deps.LoadProjectIndex(ctx, ownerUserID)
	if err != nil {
		unread := sessionapp.NewUnreadParts(h.deps.Logger)
		unread.Read(ctx, apiv3.UnreadPartProjectIndex, err)
		for i := range agentsOut {
			agentsOut[i].SetSpaces(domain.SpaceSet{Unreadable: true})
		}
		return unread.List()
	}
	for i := range agentsOut {
		var set domain.SpaceSet
		if repo := agentsOut[i].Repo; repo != "" && repo != "aucun" {
			if p, ok := idx.Resolve(domain.SessionProjectInput{AgentRepo: repo}); ok {
				set = domain.SpaceSet{Keys: domain.UnionSpaceKeys([][]string{p.Spaces}), AllSpaces: p.AllSpaces}
			}
		}
		agentsOut[i].SetSpaces(set)
	}
	return nil
}
