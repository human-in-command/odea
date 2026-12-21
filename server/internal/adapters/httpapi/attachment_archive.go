package httpapi

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// attachmentArchiveResponse is an attachment after an archive or restore call.
// Fields follow the sorted JSON names, the order the former map encoder used.
type attachmentArchiveResponse struct {
	Already    bool    `json:"already"`
	Archived   bool    `json:"archived"`
	ArchivedAt *string `json:"archived_at"`
	ArchivedBy *string `json:"archived_by"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	ThreadID   int64   `json:"thread_id"`
}

func (rt *Router) handleArchiveAttachment(w http.ResponseWriter, r *http.Request) {
	rt.handleAttachmentArchiveToggle(w, r, true)
}

func (rt *Router) handleRestoreAttachment(w http.ResponseWriter, r *http.Request) {
	rt.handleAttachmentArchiveToggle(w, r, false)
}

func (rt *Router) handleAttachmentArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("content service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	attID, err := httpx.ParsePositiveID(r.PathValue("attachment_id"), "attachment_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	by := whoName
	if by == "" {
		by = actor.Handle()
	}
	res, err := rt.deps.Content.ArchiveAttachment(r.Context(), actor, threadID, attID, actorAgentID, by, archive)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
