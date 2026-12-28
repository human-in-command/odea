package content

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func (h *Handler) HandleArchiveDocument(w http.ResponseWriter, r *http.Request) {
	h.handleDocumentArchiveToggle(w, r, true)
}

func (h *Handler) handleRestoreDocument(w http.ResponseWriter, r *http.Request) {
	h.handleDocumentArchiveToggle(w, r, false)
}

func (h *Handler) handleDocumentArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	doc, err := h.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Content.CanEditDeck(r.Context(), actor, doc.CreatedBy); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	now := h.deps.Clock.Now().UTC()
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
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("encode document archive event: %w", err))
		return
	}
	mid, err := h.deps.Content.ArchiveDocument(r.Context(), threadID, docID, archAt, archBy, contentapp.DocumentSystemEvent{
		CausedByAgent: actorAgentID,
		Content:       msgText,
		EventData:     rawEventData,
		Now:           now,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), threadID, mid, domain.MessageKindSystem)

	updated, err := h.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DocumentToJSON(updated, true))
}

func (h *Handler) handlePinDocument(w http.ResponseWriter, r *http.Request) {
	h.handleDocumentPinToggle(w, r, true)
}

func (h *Handler) handleUnpinDocument(w http.ResponseWriter, r *http.Request) {
	h.handleDocumentPinToggle(w, r, false)
}

func (h *Handler) handleDocumentPinToggle(w http.ResponseWriter, r *http.Request, pin bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	doc, err := h.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Content.CanEditDeck(r.Context(), actor, doc.CreatedBy); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	_, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	var pinAt *time.Time
	var pinBy *string
	if pin {
		pinAt = &now
		pinBy = &whoName
	}
	// One transaction for both rows, and a failure is answered with an error: a
	// document must never come back pinned when the stored pin never moved.
	if doc.DeckID != nil {
		if err := h.deps.Content.PinDocument(r.Context(), *doc.DeckID, threadID, pinAt, pinBy); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	h.maskDocumentForViewer(r.Context(), actor.UserID, &doc)
	out := DocumentToJSON(doc, true)
	out.PinnedAt = httpx.OptionalTimeString(pinAt)
	out.PinnedBy = pinBy
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) maskDocumentForViewer(ctx context.Context, viewerUserID int64, d *domain.Document) {
	if d == nil {
		return
	}
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, viewerUserID, &d.Author)
}

func (h *Handler) maskDocumentsForViewer(ctx context.Context, viewerUserID int64, list []domain.Document) {
	if len(list) == 0 {
		return
	}
	ptrs := make([]*domain.ActorIdentity, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i].Author)
	}
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, viewerUserID, ptrs...)
}
