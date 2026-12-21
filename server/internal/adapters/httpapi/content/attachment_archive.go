package content

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type attachmentArchiveResponse = apiv3.AttachmentArchiveResponse

func (h *Handler) HandleArchiveAttachment(w http.ResponseWriter, r *http.Request) {
	h.handleAttachmentArchiveToggle(w, r, true)
}

func (h *Handler) HandleRestoreAttachment(w http.ResponseWriter, r *http.Request) {
	h.handleAttachmentArchiveToggle(w, r, false)
}

func (h *Handler) handleAttachmentArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("content service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	attID, err := httpx.ParsePositiveID(r.PathValue("attachment_id"), "attachment_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	by := whoName
	if by == "" {
		by = actor.Handle()
	}
	res, err := h.deps.Content.ArchiveAttachment(r.Context(), actor, threadID, attID, actorAgentID, by, archive)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, attachmentArchiveResponse{
		Already:    res.Already,
		Archived:   res.Archived,
		ArchivedAt: httpx.OptionalTimeString(res.ArchivedAt),
		ArchivedBy: res.ArchivedBy,
		ID:         res.ID,
		Name:       res.Name,
		ThreadID:   res.ThreadID,
	})
}
