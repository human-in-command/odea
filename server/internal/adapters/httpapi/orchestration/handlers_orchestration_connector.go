package orchestration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func choiceStateMap(in map[string]string) map[string]apiv3.ChoiceState {
	if in == nil {
		return nil
	}
	out := make(map[string]apiv3.ChoiceState, len(in))
	for k, v := range in {
		out[k] = apiv3.ChoiceState(v)
	}
	return out
}

func choiceStateMapIfNonEmpty(in map[string]string) map[string]apiv3.ChoiceState {
	if len(in) == 0 {
		return nil
	}
	return choiceStateMap(in)
}

func (h *Handler) handleConnectorConfig(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	cfg, err := h.deps.Orchestration.GetConnectorConfig(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	insts := make([]apiv3.Installation, 0, len(cfg.Installations))
	for _, inst := range cfg.Installations {
		insts = append(insts, InstallationToJSON(inst))
	}
	tools := choiceStateMap(cfg.Tools)
	roots := choiceStateMap(cfg.Roots)
	toolAccounts := choiceStateMap(cfg.ToolAccounts)
	repositories := choiceStateMap(cfg.Repositories)
	trustedRoots := choiceStateMap(cfg.TrustedRoots)
	globalMCPs := choiceStateMapIfNonEmpty(cfg.GlobalMCPs)
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorConfigResponse{
		Machine:      cfg.Machine,
		Account:      cfg.Account,
		Version:      cfg.Version,
		Tools:        tools,
		Roots:        roots,
		ToolAccounts: toolAccounts,
		Repositories: repositories,
		TrustedRoots: trustedRoots,
		GlobalMCPs:   globalMCPs,
		Choices: apiv3.ConnectorChoices{
			Tools:        tools,
			Roots:        roots,
			ToolAccounts: toolAccounts,
			Repositories: repositories,
			TrustedRoots: trustedRoots,
			GlobalMCPs:   globalMCPs,
		},
		Folders:        cfg.Folders,
		Installations:  insts,
		PublicationKey: h.deps.PublishedPublicKey(),
		ServedVersion:  h.deps.ServedVersionForMachine(actor.MachineName),
		Confirmed:      true,
	})
}

func (h *Handler) handleConnectorFolders(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	folders, err := h.deps.Orchestration.GetConnectorFolders(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorFoldersResponse{
		Machine: actor.MachineName,
		Folders: folders,
	})
}

type connectorSessionMetricRequest struct {
	SessionID    int64             `json:"session_id"`
	Tool         string            `json:"tool"`
	Version      string            `json:"version"`
	Present      json.RawMessage   `json:"present"`
	Missing      json.RawMessage   `json:"missing"`
	MissingKinds map[string]string `json:"missing_kinds"`
	Metrics      struct {
		Model       string `json:"model"`
		Reasoning   string `json:"reasoning"`
		ContextUsed *int   `json:"context_used"`
		ContextMax  *int   `json:"context_max"`
		InTurn      *bool  `json:"in_turn"`
		Nature      string `json:"nature"`
		State       string `json:"state"`
		Reason      string `json:"reason"`
		MeasuredFor string `json:"measured_for"`
	} `json:"metrics"`
}

type connectorSessionsMetricsRequest struct {
	Sessions []connectorSessionMetricRequest `json:"sessions"`
}

func (h *Handler) decodeRawObjectField(w http.ResponseWriter, r *http.Request, raw json.RawMessage, dst any) bool {
	if len(raw) == 0 {
		return true
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, invalidRawJSONBodyError(err))
		return false
	}
	return true
}

func (h *Handler) connectorSessionMetricItems(w http.ResponseWriter, r *http.Request, sessions []connectorSessionMetricRequest) ([]orchestrationapp.ConnectorSessionMetricInput, bool) {
	items := make([]orchestrationapp.ConnectorSessionMetricInput, 0, len(sessions))
	for _, s := range sessions {
		item := orchestrationapp.ConnectorSessionMetricInput{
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
		measuredFor, err := parseOptionalTimestamp(s.Metrics.MeasuredFor, "measured_for")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return nil, false
		}
		item.MeasuredFor = measuredFor
		items = append(items, item)
	}
	return items, true
}

func (h *Handler) finishIdleTakenSessions(ctx context.Context, acks []orchestrationapp.ConnectorSessionAck, idleSessionIDs map[int64]bool, live domain.LiveEvent) {
	takenIDs := make([]int64, 0, len(acks))
	for _, a := range acks {
		if a.Taken {
			takenIDs = append(takenIDs, a.SessionID)
			if idleSessionIDs[a.SessionID] {
				_, _ = h.deps.Orchestration.FinishHandoffIfIdle(ctx, a.SessionID)
				_, _ = h.deps.Orchestration.MaybeSendHandoffNoteReminder(ctx, a.SessionID)
			}
		}
	}
	if len(takenIDs) > 0 {
		h.deps.PublishSessionTeamUIEventAsync(ctx, takenIDs, live)
	}
}

func sessionMetricAckEntries(acks []orchestrationapp.ConnectorSessionAck) []apiv3.SessionMetricAckEntry {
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

func (h *Handler) handleConnectorSessionsMetrics(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	batchSize := 0
	defer func() {
		timer.LogBatchIfSlow(h.deps.Logger, "PUT /api/v3/connector/sessions/metrics", actor.MachineID, batchSize)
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
	acks, err := h.deps.Orchestration.PutConnectorSessionMetrics(r.Context(), actor, items)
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
	httpx.WriteJSON(w, http.StatusOK, apiv3.SessionsMetricsResponse{Sessions: sessionMetricAckEntries(acks)})
}

type connectorActivityPermissionRequest struct {
	Tool        string `json:"tool"`
	ToolLegacy  string `json:"outil"`
	Description string `json:"description"`
}

type connectorActivityStateRequest struct {
	State  string `json:"state"`
	Detail string `json:"detail"`
	Since  string `json:"since"`
	// Permission names the tool a blocked session waits on. The
	// English keys are canonical; the legacy `outil` key is accepted.
	Permission *connectorActivityPermissionRequest `json:"permission"`
}

type connectorActivitySessionRequest struct {
	SessionID int64                          `json:"session_id"`
	Activity  *connectorActivityStateRequest `json:"activity"`
	Tokens    *apiv3.ActivityTokens          `json:"tokens"`
}

type connectorActivityRequest struct {
	Sessions []connectorActivitySessionRequest `json:"sessions"`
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

func connectorActivityItems(sessions []connectorActivitySessionRequest) []orchestrationapp.ConnectorActivityInput {
	items := make([]orchestrationapp.ConnectorActivityInput, 0, len(sessions))
	for _, s := range sessions {
		it := orchestrationapp.ConnectorActivityInput{SessionID: s.SessionID}
		if s.Activity != nil {
			it.State = s.Activity.State
			it.Detail = s.Activity.Detail
			if p := s.Activity.Permission; p != nil {
				tool := p.Tool
				if strings.TrimSpace(tool) == "" {
					tool = p.ToolLegacy
				}
				it.Permission = &orchestrationapp.ConnectorActivityPermission{Tool: tool, Description: p.Description}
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

func activityAckEntries(acks []orchestrationapp.ConnectorSessionAck) []apiv3.ActivityAckEntry {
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

func (h *Handler) handleConnectorActivity(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	batchSize := 0
	defer func() {
		timer.LogBatchIfSlow(h.deps.Logger, "PUT /api/v3/connector/activity", actor.MachineID, batchSize)
	}()
	var body connectorActivityRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	batchSize = len(body.Sessions)
	timer.Mark("decode")
	items := connectorActivityItems(body.Sessions)
	acks, err := h.deps.Orchestration.PutConnectorActivity(r.Context(), actor, items)
	timer.Mark("persist")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	idleSessionIDs := make(map[int64]bool, len(items))
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it.State), "idle") {
			idleSessionIDs[it.SessionID] = true
		}
	}
	h.finishIdleTakenSessions(r.Context(), acks, idleSessionIDs, domain.LiveSessionActivity{Sessions: []domain.LiveSessionValue{}})
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorActivityResponse{Sessions: activityAckEntries(acks)})
}
