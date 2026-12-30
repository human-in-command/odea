package content

import (
	"context"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

type secretApprovalPendingResponse struct {
	Approval           domain.SecretShareApprovalState `json:"approval"`
	ExpiresAt          string                          `json:"expires_at"`
	Note               *string                         `json:"note"`
	RecipientSessionID int64                           `json:"recipient_session_id"`
	ThreadID           int64                           `json:"thread_id"`
}

type secretApprovalAnswerResponse struct {
	Approval domain.SecretShareApprovalState `json:"approval"`
	ID       int64                           `json:"id"`
	ThreadID int64                           `json:"thread_id"`
}

func secretApprovalPendingToJSON(res contentapp.EntrustSecretResult) secretApprovalPendingResponse {
	return secretApprovalPendingResponse{
		Approval:           domain.SecretShareApprovalPending,
		ExpiresAt:          res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
		Note:               res.Record.Note,
		RecipientSessionID: res.RecipientSessionID,
		ThreadID:           res.Record.ThreadID,
	}
}

func (h *Handler) handleApproveSecretShare(writer http.ResponseWriter, request *http.Request) {
	h.answerSecretShare(writer, request, h.deps.Content.ApproveSecretShare)
}

func (h *Handler) handleRefuseSecretShare(writer http.ResponseWriter, request *http.Request) {
	h.answerSecretShare(writer, request, h.deps.Content.RefuseSecretShare)
}

func (h *Handler) answerSecretShare(
	writer http.ResponseWriter,
	request *http.Request,
	answer func(context.Context, domain.Actor, int64) (contentapp.AnsweredSecretApproval, error),
) {
	actor, _ := httpx.ActorFromContext(request.Context())
	secretID, err := httpx.ParsePositiveID(request.PathValue("secret_id"), "secret_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	answered, err := answer(request.Context(), actor, secretID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if answered.MessageID > 0 {
		h.deps.PublishThreadMessageWakeup(request.Context(), answered.Approval.ThreadID, answered.MessageID, domain.MessageKindSystem)
	}
	httpx.WriteJSON(writer, http.StatusOK, secretApprovalAnswerResponse{
		Approval: answered.Approval.State,
		ID:       answered.Approval.SecretID,
		ThreadID: answered.Approval.ThreadID,
	})
}
