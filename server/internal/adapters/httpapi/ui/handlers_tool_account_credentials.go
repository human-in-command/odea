package ui

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type toolAccountCredentialResponse struct {
	AccountID             int64                    `json:"account_id"`
	CredentialCustody     domain.CredentialCustody `json:"credential_custody"`
	CredentialState       domain.CredentialState   `json:"credential_state"`
	CredentialFingerprint *string                  `json:"credential_fingerprint"`
	CredentialUpdatedAt   *string                  `json:"credential_updated_at"`
}

func newToolAccountCredentialResponse(status domain.ManagedCredentialStatus) toolAccountCredentialResponse {
	return toolAccountCredentialResponse{
		AccountID:             status.AccountID,
		CredentialCustody:     status.Custody,
		CredentialState:       status.State,
		CredentialFingerprint: httpx.NullableStrPtr(status.Fingerprint),
		CredentialUpdatedAt:   httpx.NullableTimeStr(status.UpdatedAt),
	}
}

func (h *Handler) requestCredentialProbe(ctx context.Context, actor domain.Actor, accountID int64) {
	if h.deps.RequestCredentialProbe != nil {
		h.deps.RequestCredentialProbe(ctx, actor.UserID, accountID)
	}
}

func (h *Handler) handleUICreateToolAccount(resp http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body createToolAccountBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	key, err := body.APIKey.read()
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	status, err := h.deps.UI.CreateAPIKeySubscription(req.Context(), actor, body.Provider, body.Label, key)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	h.requestCredentialProbe(req.Context(), actor, status.AccountID)
	httpx.WriteJSON(resp, http.StatusOK, newToolAccountCredentialResponse(status))
}

func (h *Handler) handleUIStoreToolAccountCredential(resp http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(resp, req)
	if !ok {
		return
	}
	var body storeCredentialBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	key, err := body.APIKey.read()
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	status, err := h.deps.UI.StoreToolAccountCredential(req.Context(), actor, accountID, key)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	h.requestCredentialProbe(req.Context(), actor, status.AccountID)
	httpx.WriteJSON(resp, http.StatusOK, newToolAccountCredentialResponse(status))
}

func (h *Handler) handleUIRemoveToolAccountCredential(resp http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(resp, req)
	if !ok {
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	status, err := h.deps.UI.RemoveToolAccountCredential(req.Context(), actor, accountID)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, newToolAccountCredentialResponse(status))
}
