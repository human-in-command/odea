package orchestration

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleConnectorReconnect(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	waitDur, err := parseWaitSeconds(r.URL.Query().Get("wait"), 0)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if waitDur > 25*time.Second {
		waitDur = 25 * time.Second
	}
	_ = httpx.DisableWriteDeadline(w)

	known := strings.TrimSpace(r.URL.Query().Get("known"))
	flow, err := h.deps.Orchestration.WaitConnectorReconnect(r.Context(), actor, known, waitDur)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if flow == nil {
		httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectFlowResponse{Flow: nil})
		return
	}
	stream := ReconnectStreamToJSON(*flow)
	httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectFlowResponse{Flow: &stream})
}

func (h *Handler) handleConnectorReconnectStep(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	streamID := strings.TrimSpace(r.PathValue("id"))
	var body struct {
		Step         string `json:"step"`
		URL          string `json:"url"`
		UserCode     string `json:"user_code"`
		AwaitingCode *bool  `json:"awaiting_code"`
		Message      string `json:"message"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, err := h.deps.Orchestration.ReportConnectorReconnectStep(r.Context(), actor, streamID, orchestrationapp.ReconnectStepInput{
		Step:         body.Step,
		URL:          body.URL,
		UserCode:     body.UserCode,
		AwaitingCode: body.AwaitingCode,
		Message:      body.Message,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectStepResponse{
		OK:   true,
		Flow: ReconnectStreamToJSON(updated),
	})
}

func (h *Handler) handleConnectorAcks(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body struct {
		Acks []struct {
			SessionID int64  `json:"session_id"`
			UpTo      string `json:"up_to"`
		} `json:"acks"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in := make([]orchestrationapp.ConnectorAckInput, 0, len(body.Acks))
	for _, a := range body.Acks {
		in = append(in, orchestrationapp.ConnectorAckInput{
			SessionID: a.SessionID,
			UpTo:      a.UpTo,
		})
	}
	results, err := h.deps.Orchestration.AckConnectorDelivery(r.Context(), actor, in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	ack := make([]apiv3.ConnectorAckEntry, 0, len(results))
	for _, res := range results {
		entry := apiv3.ConnectorAckEntry{
			SessionID: res.SessionID,
			Taken:     res.Taken,
		}
		if res.Taken {
			cursor := res.Cursor
			entry.Cursor = &cursor
		} else {
			code := res.Code
			entry.Code = &code
			cause := res.Cause
			entry.Cause = &cause
		}
		ack = append(ack, entry)
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorAcksResponse{Acks: ack})
}

func (h *Handler) handleConnectorClaimDelivery(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Deliverer string `json:"deliverer"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	claimed, err := h.deps.Orchestration.ClaimSessionDelivery(r.Context(), actor, sessionID, body.Deliverer)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ClaimDeliveryResponse{
		OK:        true,
		SessionID: claimed.SessionID,
		Deliverer: domain.Deliverer(claimed.Deliverer),
		ClaimedAt: claimed.ClaimedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleConnectorReleaseDelivery(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Orchestration.ReleaseSessionDelivery(r.Context(), actor, sessionID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleConnectorPending(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		MessageIDs []int64 `json:"message_ids"`
		Since      string  `json:"since"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sincePtr, err := parseOptionalTimestamp(body.Since, "since")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var since time.Time
	if sincePtr != nil {
		since = *sincePtr
	}
	lineID, err := h.deps.Orchestration.AnnounceTurnWait(r.Context(), actor, sessionID, body.MessageIDs, since)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PendingLineResponse{LineID: lineID})
}

func (h *Handler) handleConnectorPendingDelivered(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	lineID, err := httpx.ParsePositiveID(r.PathValue("line_id"), "line_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	placed, err := h.deps.Orchestration.MarkTurnWaitDelivered(r.Context(), actor, sessionID, lineID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PendingDeliveredResponse{OK: true, Placed: placed})
}

func (h *Handler) handlePutServedWelcome(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Tool          string `json:"tool"`
		Source        string `json:"source"`
		Body          string `json:"body"`
		Characters    int    `json:"characters"`
		Bytes         int    `json:"bytes"`
		MaxCharacters int    `json:"max_characters"`
		MaxBytes      int    `json:"max_bytes"`
		Short         bool   `json:"short"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	saved, err := h.deps.Orchestration.SaveServedWelcome(r.Context(), actor, sessionID, orchestrationapp.ServedWelcomeInput{
		Tool:          body.Tool,
		Source:        body.Source,
		Body:          body.Body,
		Characters:    body.Characters,
		Bytes:         body.Bytes,
		MaxCharacters: body.MaxCharacters,
		MaxBytes:      body.MaxBytes,
		Short:         body.Short,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ServedWelcomeResponse{
		SessionID:     saved.SessionID,
		Tool:          saved.Tool,
		Source:        saved.Source,
		Characters:    saved.Characters,
		Bytes:         saved.Bytes,
		MaxCharacters: saved.MaxCharacters,
		MaxBytes:      saved.MaxBytes,
		Short:         saved.IsShort,
		ServedAt:      saved.ServedAt.UTC().Format(time.RFC3339Nano),
	})
}

type connectorChoicesResponseJSON struct {
	OK           bool              `json:"ok"`
	Version      string            `json:"version"`
	Tools        map[string]string `json:"tools"`
	Roots        map[string]string `json:"roots"`
	ToolAccounts map[string]string `json:"tool_accounts"`
	Repositories map[string]string `json:"repositories"`
	TrustedRoots map[string]string `json:"trusted_roots"`
}

func (h *Handler) handleConnectorChoices(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body struct {
		Tools        map[string]string `json:"tools"`
		Roots        map[string]string `json:"roots"`
		ToolAccounts map[string]string `json:"tool_accounts"`
		Repositories map[string]string `json:"repositories"`
		TrustedRoots map[string]string `json:"trusted_roots"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	cfg, err := h.deps.Orchestration.PutConnectorChoices(r.Context(), actor, orchestrationapp.ConnectorChoicesInput{
		Tools:        body.Tools,
		Roots:        body.Roots,
		ToolAccounts: body.ToolAccounts,
		Repositories: body.Repositories,
		TrustedRoots: body.TrustedRoots,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, connectorChoicesResponseJSON{
		OK:           true,
		Version:      cfg.Version,
		Tools:        cfg.Tools,
		Roots:        cfg.Roots,
		ToolAccounts: cfg.ToolAccounts,
		Repositories: cfg.Repositories,
		TrustedRoots: cfg.TrustedRoots,
	})
}

type toolConnectionSavedJSON struct {
	Tool      string                     `json:"tool"`
	State     domain.ToolConnectionState `json:"state"`
	Since     *string                    `json:"since"`
	ExpiresOn *string                    `json:"expires_on"`
	Reconnect bool                       `json:"reconnect"`
	Reason    *string                    `json:"reason"`
	Source    *string                    `json:"source"`
	Pending   *int                       `json:"pending"`
	UpdatedAt string                     `json:"updated_at"`
}

type putToolConnectionsResponseJSON struct {
	OK              bool                      `json:"ok"`
	ToolConnections []toolConnectionSavedJSON `json:"tool_connections"`
}

func (h *Handler) handleConnectorToolConnections(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body struct {
		ToolConnections []struct {
			Tool      string `json:"tool"`
			State     string `json:"state"`
			Since     string `json:"since"`
			ExpiresOn string `json:"expires_on"`
			Reconnect bool   `json:"reconnect"`
			Reason    string `json:"reason"`
			Source    string `json:"source"`
			Pending   *int   `json:"pending"`
		} `json:"tool_connections"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]orchestrationapp.ConnectorToolConnectionInput, 0, len(body.ToolConnections))
	for _, tc := range body.ToolConnections {
		since, err := parseOptionalTimestamp(tc.Since, "since")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		expiresOn, err := parseOptionalTimestamp(tc.ExpiresOn, "expires_on")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		items = append(items, orchestrationapp.ConnectorToolConnectionInput{
			Tool:      tc.Tool,
			State:     tc.State,
			Since:     since,
			ExpiresOn: expiresOn,
			Reconnect: tc.Reconnect,
			Reason:    tc.Reason,
			Source:    tc.Source,
			Pending:   tc.Pending,
		})
	}
	saved, err := h.deps.Orchestration.PutConnectorToolConnections(r.Context(), actor, items)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := make([]toolConnectionSavedJSON, 0, len(saved))
	for _, tc := range saved {
		out = append(out, toolConnectionSavedJSON{
			Tool:      tc.Tool,
			State:     domain.ToolConnectionState(tc.State),
			Since:     httpx.NullableTimeStr(tc.Since),
			ExpiresOn: httpx.NullableTimeStr(tc.ExpiresOn),
			Reconnect: tc.Reconnect,
			Reason:    httpx.NullableStrPtr(tc.Reason),
			Source:    httpx.NullableStrPtr(tc.Source),
			Pending:   tc.Pending,
			UpdatedAt: tc.UpdatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, putToolConnectionsResponseJSON{OK: true, ToolConnections: out})
}
