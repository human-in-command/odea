package toolaccounts

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

const keyEntrustmentBodyBytes = 4 << 10

type keyEntrustmentBody struct {
	Machine  string `json:"machine" api:"required,max=200,min=1"`
	ThreadID int64  `json:"thread_id" api:"required"`
}

type screenKeyEntrustmentBody struct {
	AccountID int64  `json:"account_id" api:"required"`
	Machine   string `json:"machine" api:"required,max=200,min=1"`
	Confirm   bool   `json:"confirm" api:"default=false"`
}

func (h *Handler) handleAskKeyEntrustment(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	accountID, err := httpx.ParsePositiveID(req.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body keyEntrustmentBody
	if err := httpx.DecodeJSON(resp, req, &body, keyEntrustmentBodyBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	request, created, err := h.deps.ToolAccounts.AskKeyEntrustment(req.Context(), actor, accountID, body.Machine, body.ThreadID)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(resp, status, apiv3.KeyEntrustmentRecorded{Entrustment: keyEntrustmentToJSON(request), Created: created})
}

func (h *Handler) handleScreenKeyEntrustment(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	var body screenKeyEntrustmentBody
	if err := httpx.DecodeJSON(resp, req, &body, keyEntrustmentBodyBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	request, err := h.deps.ToolAccounts.EntrustKeyFromScreen(req.Context(), actor, body.AccountID, body.Machine, body.Confirm)
	h.writeKeyEntrustment(resp, req, http.StatusAccepted, request, err)
}

func (h *Handler) handleApproveKeyEntrustment(resp http.ResponseWriter, req *http.Request) {
	h.answerKeyEntrustment(resp, req, h.deps.ToolAccounts.ApproveKeyEntrustment)
}

func (h *Handler) handleRefuseKeyEntrustment(resp http.ResponseWriter, req *http.Request) {
	h.answerKeyEntrustment(resp, req, h.deps.ToolAccounts.RefuseKeyEntrustment)
}

func (h *Handler) answerKeyEntrustment(resp http.ResponseWriter, req *http.Request,
	answer func(context.Context, domain.Actor, int64) (toolaccountsports.SubscriptionRequest, error),
) {
	actor, _ := httpx.ActorFromContext(req.Context())
	requestID, err := httpx.ParsePositiveID(req.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	request, err := answer(req.Context(), actor, requestID)
	h.writeKeyEntrustment(resp, req, http.StatusOK, request, err)
}

func (h *Handler) writeKeyEntrustment(resp http.ResponseWriter, req *http.Request, status int, request toolaccountsports.SubscriptionRequest, err error) {
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, status, apiv3.KeyEntrustmentRecorded{Entrustment: keyEntrustmentToJSON(request)})
}

func (h *Handler) handleConnectorEntrustedKey(resp http.ResponseWriter, req *http.Request) {
	resp.Header().Set("Cache-Control", "no-store")
	actor, ok := httpx.RequireConnectorMachine(resp, req, h.deps.Logger)
	if !ok {
		return
	}
	actionID, err := httpx.ParsePositiveID(req.PathValue("action_id"), "action_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body apiv3.CredentialEntrustKeyRequest
	if err := httpx.DecodeJSON(resp, req, &body, keyEntrustmentBodyBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	key, refusal := domain.NewAPIKey(body.Key)
	if refusal != nil {
		httpx.WriteError(resp, req, h.deps.Logger, refusal)
		return
	}
	if err := h.deps.ToolAccounts.ReceiveEntrustedKey(req.Context(), actor, actionID, key); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, apiv3.CredentialEntrustKeyResponse{State: apiv3.CredentialEntrustmentDone})
}

func keyEntrustmentToJSON(request toolaccountsports.SubscriptionRequest) apiv3.KeyEntrustment {
	return apiv3.KeyEntrustment{
		ID:            request.ID,
		ToolAccountID: request.ToolAccountID,
		Machine:       request.Machine,
		State:         request.State,
		StopsTools:    append([]string{}, request.StopsTools...),
		ExpiresAt:     request.ExpiresAt.UTC(),
	}
}
