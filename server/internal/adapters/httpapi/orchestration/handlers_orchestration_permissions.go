package orchestration

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleConnectorRotation(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body struct {
		Force bool `json:"force"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	callerTokenHash := ""
	if rawTok := strings.TrimSpace(r.Header.Get("X-Odea-Token")); rawTok != "" {
		sum := sha256.Sum256([]byte(rawTok))
		callerTokenHash = hex.EncodeToString(sum[:])
	}
	res, err := h.deps.Orchestration.RotateMachineToken(r.Context(), actor, callerTokenHash, body.Force)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	payload := apiv3.RotationResponse{
		Renewed: res.Renewed,
		NextAt:  res.NextAt.UTC().Format(time.RFC3339Nano),
	}
	if res.Renewed {
		token := res.Token
		payload.Token = &token
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (h *Handler) handleConnectorPutPermissions(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body struct {
		SessionID      int64           `json:"session_id"`
		RequestID      string          `json:"request_id"`
		Type           string          `json:"type"`
		Tool           string          `json:"tool"`
		Input          json.RawMessage `json:"input"`
		InputTruncated bool            `json:"input_truncated"`
		InputSHA256    string          `json:"input_sha256"`
		Options        []string        `json:"options"`
		Since          string          `json:"since"`
		ExpiresOn      string          `json:"expires_on"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var inputAny any
	if len(body.Input) > 0 {
		if err := json.Unmarshal(body.Input, &inputAny); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, invalidRawJSONBodyError(err))
			return
		}
	}
	since, err := parseOptionalTimestamp(body.Since, "since")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	expiresOn, err := parseOptionalTimestamp(body.ExpiresOn, "expires_on")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	saved, err := h.deps.Orchestration.PutConnectorPermission(r.Context(), actor, orchestrationapp.ConnectorPermissionInput{
		SessionID:      body.SessionID,
		RequestID:      body.RequestID,
		Type:           body.Type,
		Tool:           body.Tool,
		Input:          inputAny,
		InputTruncated: body.InputTruncated,
		InputSHA256:    body.InputSHA256,
		Options:        body.Options,
		Since:          since,
		ExpiresOn:      expiresOn,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PutPermissionResponse{
		OK:        true,
		ID:        saved.ID,
		RequestID: saved.RequestID,
		State:     apiv3.PermissionRequestState(saved.State),
	})
}

func (h *Handler) handleConnectorPermissionAnswer(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	requestID := strings.TrimSpace(r.PathValue("id"))
	waitDur, err := parseWaitSeconds(r.URL.Query().Get("wait"), 25*time.Second)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	_ = httpx.DisableWriteDeadline(w)

	pr, err := h.deps.Orchestration.WaitPermissionAnswer(r.Context(), actor, requestID, waitDur)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PermissionAnswerResponse{
		RequestID:   pr.RequestID,
		State:       apiv3.PermissionRequestState(pr.State),
		Decision:    decisionPtr(pr.Decision),
		Reason:      httpx.NullableStrPtr(pr.Reason),
		InputSHA256: httpx.NullableStrPtr(pr.InputSHA256),
		DecidedAt:   httpx.NullableTimeStr(pr.DecidedAt),
	})
}

type decidePermissionResponseJSON struct {
	ID        int64                         `json:"id"`
	RequestID string                        `json:"request_id"`
	State     domain.PermissionRequestState `json:"state"`
	Decision  *domain.PermissionDecision    `json:"decision"`
	Reason    *string                       `json:"reason"`
	DecidedAt *string                       `json:"decided_at"`
}

func (h *Handler) handleDecidePermission(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	requestRef := strings.TrimSpace(r.PathValue("id"))
	var body struct {
		Decision    string `json:"decision"`
		Reason      string `json:"reason"`
		InputSHA256 string `json:"input_sha256"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, err := h.deps.Orchestration.DecidePermission(r.Context(), actor, requestRef, body.Decision, body.Reason, body.InputSHA256)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, decidePermissionResponseJSON{
		ID:        updated.ID,
		RequestID: updated.RequestID,
		State:     domain.PermissionRequestState(updated.State),
		Decision:  decisionPtr(updated.Decision),
		Reason:    httpx.NullableStrPtr(updated.Reason),
		DecidedAt: httpx.NullableTimeStr(updated.DecidedAt),
	})
}

func decisionPtr(s string) *domain.PermissionDecision {
	if s == "" {
		return nil
	}
	d := domain.PermissionDecision(s)
	return &d
}

func (h *Handler) handleConnectorDeletePermission(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	requestID := strings.TrimSpace(r.PathValue("id"))
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if err := h.deps.Orchestration.DeleteConnectorPermission(r.Context(), actor, requestID, reason); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
