package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleShareAttachment(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body apiv3.AttachmentShareRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	att, msgID, err := h.deps.Content.ShareAttachment(r.Context(), actor, threadID, body.SourceThreadID, body.AttachmentID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), threadID, msgID, domain.MessageKindMessage)
	shown := []domain.Attachment{att}
	h.maskAttachmentsForViewer(r.Context(), actor.UserID, shown)
	httpx.WriteJSON(w, http.StatusCreated, attachmentUploadResponse{
		Attachment: AttachmentToJSON(shown[0]),
		Message:    &attachmentUploadMessage{ID: msgID},
	})
}
