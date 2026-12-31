package runtime

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *handler) handleConnectorPutPermissions(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body permissionRequestBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var inputAny any
	if len(body.Input) > 0 {
		if err := json.Unmarshal(body.Input, &inputAny); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, httpx.InvalidRawJSONBodyError(err))
			return
		}
	}
	since, err := httpx.ParseOptionalTimestamp(body.Since, "since")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	expiresOn, err := httpx.ParseOptionalTimestamp(body.ExpiresOn, "expires_on")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	saved, err := h.deps.Runtime.PutConnectorPermission(r.Context(), actor, runtimeapp.ConnectorPermissionInput{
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

func (h *handler) handleConnectorPermissionAnswer(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	requestID := strings.TrimSpace(r.PathValue("id"))
	waitDur, err := httpx.ParseWaitSeconds(r.URL.Query().Get("wait"), 25*time.Second)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	_ = httpx.DisableWriteDeadline(w)

	pr, err := h.deps.Runtime.WaitPermissionAnswer(r.Context(), actor, requestID, waitDur)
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

func (h *handler) handleDecidePermission(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	requestRef := strings.TrimSpace(r.PathValue("id"))
	var body permissionAnswerBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, err := h.deps.Runtime.DecidePermission(r.Context(), actor, requestRef, body.Decision, body.Reason, body.InputSHA256)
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

func (h *handler) handleConnectorDeletePermission(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	requestID := strings.TrimSpace(r.PathValue("id"))
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if err := h.deps.Runtime.DeleteConnectorPermission(r.Context(), actor, requestID, reason); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
