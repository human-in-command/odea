package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleShareAttachment(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body apiv3.AttachmentShareRequest
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	att, msgID, err := h.deps.Content.ShareAttachment(request.Context(), actor, threadID, body.SourceThreadID, body.AttachmentID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(request.Context(), threadID, msgID, domain.MessageKindMessage)
	shown := []domain.Attachment{att}
	h.maskAttachmentsForViewer(request.Context(), actor.UserID, shown)
	httpx.WriteJSON(writer, http.StatusCreated, attachmentUploadResponse{
		Attachment: AttachmentToJSON(shown[0]),
		Message:    &attachmentUploadMessage{ID: msgID},
	})
}
