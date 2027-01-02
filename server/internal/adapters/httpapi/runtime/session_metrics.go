package runtime

import (
	"context"
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type sessionMetricsBody struct {
	_           struct{} `api:"name=MetricIn"`
	Model       string   `json:"model" api:"null,max=100"`
	Reasoning   string   `json:"reasoning" api:"null,max=40"`
	ContextUsed *int     `json:"context_used"`
	ContextMax  *int     `json:"context_max"`
	InTurn      *bool    `json:"in_turn"`
	Nature      string   `json:"nature" api:"null,max=20"`
	State       string   `json:"state" api:"null,max=10"`
	Reason      string   `json:"reason" api:"null,max=300"`
	MeasuredFor string   `json:"measured_for" api:"null,max=40"`
}

type connectorSessionMetricRequest struct {
	_            struct{}           `api:"name=SessionMesureeIn"`
	SessionID    int64              `json:"session_id" api:"required"`
	Tool         string             `json:"tool" api:"null,max=40"`
	Version      string             `json:"version" api:"null,max=40"`
	Present      json.RawMessage    `json:"present" api:"type=@capabilityMap"`
	Missing      json.RawMessage    `json:"missing" api:"type=@stringMap"`
	MissingKinds map[string]string  `json:"missing_kinds" api:"type=@stringMap"`
	Metrics      sessionMetricsBody `json:"metrics"`
	_            *int               `api:"unread,name=contract"`
}

type connectorSessionsMetricsRequest struct {
	_        struct{}                        `api:"name=MachineMetricsIn"`
	Sessions []connectorSessionMetricRequest `json:"sessions" api:"required,max=200"`
}

func (h *handler) decodeRawObjectField(w http.ResponseWriter, r *http.Request, raw json.RawMessage, dst any) bool {
	if len(raw) == 0 {
		return true
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, httpx.InvalidRawJSONBodyError(err))
		return false
	}
	return true
}

func (h *handler) connectorSessionMetricItems(w http.ResponseWriter, r *http.Request, sessions []connectorSessionMetricRequest) ([]runtimeapp.ConnectorSessionMetricInput, bool) {
	items := make([]runtimeapp.ConnectorSessionMetricInput, 0, len(sessions))
	for _, s := range sessions {
		item := runtimeapp.ConnectorSessionMetricInput{
			SessionID:    s.SessionID,
			Tool:         s.Tool,
			Version:      s.Version,
			MissingKinds: s.MissingKinds,
			Model:        s.Metrics.Model,
			Reasoning:    s.Metrics.Reasoning,
			ContextUsed:  s.Metrics.ContextUsed,
			ContextMax:   s.Metrics.ContextMax,
			InTurn:       s.Metrics.InTurn,
			Nature:       s.Metrics.Nature,
			MetricState:  s.Metrics.State,
			MetricReason: s.Metrics.Reason,
		}
		if !h.decodeRawObjectField(w, r, s.Present, &item.Present) {
			return nil, false
		}
		if !h.decodeRawObjectField(w, r, s.Missing, &item.Missing) {
			return nil, false
		}
		measuredFor, err := httpx.ParseOptionalTimestamp(s.Metrics.MeasuredFor, "measured_for")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return nil, false
		}
		item.MeasuredFor = measuredFor
		items = append(items, item)
	}
	return items, true
}

func (h *handler) finishIdleTakenSessions(ctx context.Context, acks []runtimeapp.ConnectorSessionAck, idleSessionIDs map[int64]bool, live domain.LiveEvent) {
	takenIDs := make([]int64, 0, len(acks))
	idleIDs := make([]int64, 0, len(idleSessionIDs))
	seenIdle := make(map[int64]bool, len(idleSessionIDs))
	for _, a := range acks {
		if a.Taken {
			takenIDs = append(takenIDs, a.SessionID)
			if idleSessionIDs[a.SessionID] && !seenIdle[a.SessionID] {
				seenIdle[a.SessionID] = true
				idleIDs = append(idleIDs, a.SessionID)
			}
		}
	}
	if len(idleIDs) > 0 {
		// Failures here are retried by the handoff sweeper.
		if _, err := h.deps.Handoffs.FinishHandoffsIfIdle(ctx, idleIDs); err != nil && h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "finish idle handoffs failed", "sessions", len(idleIDs), "error", err)
		}
		if _, err := h.deps.Handoffs.MaybeSendHandoffNoteReminders(ctx, idleIDs); err != nil && h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "handoff note reminders failed", "sessions", len(idleIDs), "error", err)
		}
	}
	if len(takenIDs) > 0 {
		h.deps.PublishSessionTeamUIEventAsync(ctx, takenIDs, live)
	}
}

func sessionMetricAckEntries(acks []runtimeapp.ConnectorSessionAck) []apiv3.SessionMetricAckEntry {
	out := make([]apiv3.SessionMetricAckEntry, 0, len(acks))
	for _, a := range acks {
		entry := apiv3.SessionMetricAckEntry{
			SessionID: a.SessionID,
			Taken:     a.Taken,
		}
		if !a.Taken {
			code := a.Code
			entry.Code = &code
			reason := a.Reason
			entry.Reason = &reason
		}
		if a.AutoHandoffTriggered {
			triggered := true
			entry.AutoHandoffTriggered = &triggered
		}
		if a.Taken {
			obs := a.ObservedCompactions
			if obs == nil {
				obs = []int64{}
			}
			entry.ObservedCompactions = &obs
		}
		out = append(out, entry)
	}
	return out
}

func (h *handler) handleConnectorSessionsMetrics(w http.ResponseWriter, r *http.Request) {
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
	var body connectorSessionsMetricsRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	batchSize = len(body.Sessions)
	timer.Mark("decode")
	items, ok := h.connectorSessionMetricItems(w, r, body.Sessions)
	if !ok {
		return
	}
	acks, err := h.deps.Runtime.PutConnectorSessionMetrics(r.Context(), actor, items)
	timer.Mark("persist")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	idleSessionIDs := make(map[int64]bool, len(items))
	for _, it := range items {
		if it.InTurn != nil && !*it.InTurn {
			idleSessionIDs[it.SessionID] = true
		}
	}
	h.finishIdleTakenSessions(r.Context(), acks, idleSessionIDs, domain.LiveSessionMetrics{Sessions: []domain.LiveSessionValue{}})
	timer.Mark("post_idle")
	httpx.WriteJSON(w, http.StatusOK, apiv3.SessionsMetricsResponse{Sessions: sessionMetricAckEntries(acks)})
}
