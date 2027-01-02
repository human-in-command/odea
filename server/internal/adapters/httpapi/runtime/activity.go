package runtime

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type connectorActivityPermissionRequest struct {
	_           struct{} `api:"name=PermissionIn"`
	Tool        string   `json:"tool" api:"null,max=200"`
	Description string   `json:"description" api:"null"`
}

type connectorActivityStateRequest struct {
	_          struct{} `api:"name=ActivityIn"`
	State      string   `json:"state" api:"required,max=20"`
	Detail     string   `json:"detail" api:"null,max=40"`
	Since      string   `json:"since" api:"null,max=40"`
	Background bool     `json:"background" api:"null"`
	// Permission names the awaited tool.

	Permission *connectorActivityPermissionRequest `json:"permission" api:"title=-"`
}

type connectorActivitySessionRequest struct {
	_         struct{}                       `api:"name=SessionActiviteIn"`
	SessionID int64                          `json:"session_id" api:"required"`
	Activity  *connectorActivityStateRequest `json:"activity" api:"title=-"`
	Tokens    *apiv3.ActivityTokens          `json:"tokens" api:"title=-"`
}

type connectorActivityRequest struct {
	_        struct{}                          `api:"name=HostActivityIn"`
	Sessions []connectorActivitySessionRequest `json:"sessions" api:"required,max=200"`
}

func connectorActivitySince(raw string) *time.Time {
	rawSince := strings.TrimSpace(raw)
	if rawSince == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339Nano, rawSince); err == nil {
		ts := parsed.UTC()
		return &ts
	}
	if parsed, err := time.Parse(time.RFC3339, rawSince); err == nil {
		ts := parsed.UTC()
		return &ts
	}
	return nil
}

func connectorActivityItems(sessions []connectorActivitySessionRequest) []runtimeapp.ConnectorActivityInput {
	items := make([]runtimeapp.ConnectorActivityInput, 0, len(sessions))
	for _, s := range sessions {
		it := runtimeapp.ConnectorActivityInput{SessionID: s.SessionID}
		if s.Activity != nil {
			it.State = s.Activity.State
			it.Detail = s.Activity.Detail
			it.Background = s.Activity.Background
			if p := s.Activity.Permission; p != nil {
				it.Permission = &runtimeapp.ConnectorActivityPermission{Tool: p.Tool, Description: p.Description}
			}
			it.Since = connectorActivitySince(s.Activity.Since)
		}
		if s.Tokens != nil {
			it.InputTokens = s.Tokens.Input
			it.OutputTokens = s.Tokens.Output
			it.CacheReadTokens = s.Tokens.CacheRead
			it.CacheWriteTokens = s.Tokens.CacheWrite
			it.CacheWrite5mTokens = s.Tokens.CacheWrite5m
			it.CacheWrite1hTokens = s.Tokens.CacheWrite1h
			it.PromptTokens = s.Tokens.PromptTokens
			it.PromptTokensPerCall = s.Tokens.PromptTokensPerCall
			it.Requests = s.Tokens.Requests
		}
		items = append(items, it)
	}
	return items
}

func activityAckEntries(acks []runtimeapp.ConnectorSessionAck) []apiv3.ActivityAckEntry {
	out := make([]apiv3.ActivityAckEntry, 0, len(acks))
	for _, a := range acks {
		entry := apiv3.ActivityAckEntry{
			SessionID: a.SessionID,
			Taken:     a.Taken,
		}
		if !a.Taken {
			code := a.Code
			entry.Code = &code
			reason := a.Reason
			entry.Reason = &reason
		}
		out = append(out, entry)
	}
	return out
}

func (h *handler) handleConnectorActivity(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	batchSize := 0
	defer func() {
		timer.Describe("machine_id", actor.MachineID, "batch_size", batchSize)
	}()
	var body connectorActivityRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	batchSize = len(body.Sessions)
	timer.Mark("decode")
	items := connectorActivityItems(body.Sessions)
	acks, err := h.deps.Runtime.PutConnectorActivity(r.Context(), actor, items)
	timer.Mark("persist")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	idleSessionIDs := make(map[int64]bool, len(items))
	for _, it := range items {
		if runtimeapp.IsIdleActivityState(it.State) {
			idleSessionIDs[it.SessionID] = true
		}
	}
	h.finishIdleTakenSessions(r.Context(), acks, idleSessionIDs, domain.LiveSessionActivity{Sessions: []domain.LiveSessionValue{}})
	timer.Mark("post_idle")
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorActivityResponse{Sessions: activityAckEntries(acks)})
}
