package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
)

func (rt *Router) handleArchiveDocument(w http.ResponseWriter, r *http.Request) {
	rt.handleDocumentArchiveToggle(w, r, true)
}

func (rt *Router) handleRestoreDocument(w http.ResponseWriter, r *http.Request) {
	rt.handleDocumentArchiveToggle(w, r, false)
}

func (rt *Router) handleDocumentArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	doc, err := rt.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	now := rt.deps.Clock.Now().UTC()
	var archAt *time.Time
	var archBy *string
	archiveAction := domain.DocumentArchiveActionRestore
	msgText := fmt.Sprintf("%s restored %q", whoName, doc.Title)
	if archive {
		archAt = &now
		archBy = &whoName
		archiveAction = domain.DocumentArchiveActionArchive
		msgText = fmt.Sprintf("%s archived %q", whoName, doc.Title)
	}
	_, rawEventData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:         domain.HumanEventActor(whoName),
		ArchiveAction: archiveAction,
		DocumentID:    docID,
		ThreadID:      threadID,
		Title:         doc.Title,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("encode document archive event: %w", err))
		return
	}
	mid, err := rt.deps.Content.ArchiveDocument(r.Context(), threadID, docID, archAt, archBy, app.DocumentSystemEvent{
		CausedByAgent: actorAgentID,
		Content:       msgText,
		EventData:     rawEventData,
		Now:           now,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	rt.publishThreadMessageWakeup(r.Context(), threadID, mid, domain.MessageKindSystem)

	updated, err := rt.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, documentToJSON(updated, true))
}

func (rt *Router) handlePinDocument(w http.ResponseWriter, r *http.Request) {
	rt.handleDocumentPinToggle(w, r, true)
}

func (rt *Router) handleUnpinDocument(w http.ResponseWriter, r *http.Request) {
	rt.handleDocumentPinToggle(w, r, false)
}

func (rt *Router) handleDocumentPinToggle(w http.ResponseWriter, r *http.Request, pin bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	doc, err := rt.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	_, _, whoName, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	now := rt.deps.Clock.Now().UTC()
	var pinAt *time.Time
	var pinBy *string
	if pin {
		pinAt = &now
		pinBy = &whoName
	}
	// One transaction for both rows, and a failure is answered with an error: a
	// document must never come back pinned when the stored pin never moved.
	if doc.DeckID != nil {
		if err := rt.deps.Content.PinDocument(r.Context(), *doc.DeckID, threadID, pinAt, pinBy); err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	}
	rt.maskDocumentForViewer(r.Context(), actor.UserID, &doc)
	out := documentToJSON(doc, true)
	out.PinnedAt = httpx.OptionalTimeString(pinAt)
	out.PinnedBy = pinBy
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (rt *Router) maskDocumentForViewer(ctx context.Context, viewerUserID int64, d *domain.Document) {
	if d == nil {
		return
	}
	rt.maskActorIdentitiesForViewer(ctx, viewerUserID, &d.Author)
}

func (rt *Router) maskDocumentsForViewer(ctx context.Context, viewerUserID int64, list []domain.Document) {
	if len(list) == 0 {
		return
	}
	ptrs := make([]*domain.ActorIdentity, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i].Author)
	}
	rt.maskActorIdentitiesForViewer(ctx, viewerUserID, ptrs...)
}
