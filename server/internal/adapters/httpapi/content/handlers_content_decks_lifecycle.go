package content

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleArchiveDeck(w http.ResponseWriter, r *http.Request) {
	var body doneBody
	if r.Body != nil && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes)
	}
	h.archiveDeck(w, r, body.Done)
}

func (h *Handler) handleUIArchiveDeck(writer http.ResponseWriter, request *http.Request) {
	var body uiDoneBody
	if request.Body != nil && request.ContentLength != 0 {
		_ = httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes)
	}
	h.archiveDeck(writer, request, body.Done)
}

func (h *Handler) archiveDeck(writer http.ResponseWriter, request *http.Request, done bool) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(request.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}

	thread, err := h.LoadThreadForDeckAction(request.Context(), actor, threadID, true)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := h.LookupDeckActor(request.Context(), actor)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	round, ok := h.readerRound(writer, request)
	if !ok {
		return
	}
	updated, woken, err := h.deps.Content.ArchiveOrExitDeck(request.Context(), contentapp.DeckArchiveInput{
		Actor:            actor,
		Thread:           thread,
		DeckID:           deckID,
		ActorAgentID:     actorAgentID,
		WhoName:          whoName,
		Done:             done,
		Round:            round,
		BuildExitMessage: BuildDeckReviewExitMessage,
		PublishMessage: func(ctx context.Context, tid, mid int64) {
			h.deps.PublishThreadMessageWakeup(ctx, tid, mid, domain.MessageKindSystem)
		},
		WakeHibernated:     h.deps.WakeHibernatedThread,
		WakeHibernatedLine: h.deps.WakeHibernatedLine,
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(request.Context(), actor, threadID, updated, true)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, deckLifecycleResponse{DeckResponse: out, Woken: woken})
}

func (h *Handler) handleRestoreDeck(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID = deck.ID
	if ref := domain.CanArchiveDeckInThread(deck.IsOrigin, deck.OriginThreadID); ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	if err := h.deps.Content.CanEditDeck(r.Context(), actor, threadID, deck.OwnerAgent); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	now := h.deps.Clock.Now().UTC()
	_, rawEventData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:         domain.HumanEventActor(whoName),
		ArchiveAction: domain.DocumentArchiveActionRestore,
		Deck:          true,
		DocumentID:    deckID,
		ThreadID:      threadID,
		Title:         deck.Title,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("encode deck restore event: %w", err))
		return
	}
	mid, err := h.deps.Content.ArchiveDeck(r.Context(), threadID, deckID, nil, nil, contentapp.DeckSystemEvent{
		CausedByAgent: actorAgentID,
		Content:       fmt.Sprintf("%s restored %q", whoName, deck.Title),
		EventData:     rawEventData,
		Now:           now,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), threadID, mid, domain.MessageKindSystem)

	updated, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(r.Context(), actor, threadID, updated, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) handlePinDeck(w http.ResponseWriter, r *http.Request) {
	h.handleDeckPinToggle(w, r, true)
}

func (h *Handler) handleUnpinDeck(w http.ResponseWriter, r *http.Request) {
	h.handleDeckPinToggle(w, r, false)
}

func (h *Handler) handleConfirmDeck(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, deck, err := h.loadPinnableDeck(request, actor)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if err := h.deps.Content.ConfirmPinnedDeck(request.Context(), threadID, deck); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(request.Context(), actor, threadID, deck, true)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, out)
}

func (h *Handler) loadPinnableDeck(request *http.Request, actor domain.Actor) (int64, domain.Deck, error) {
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		return 0, domain.Deck{}, err
	}
	deckID, err := httpx.ParsePositiveID(request.PathValue("document_id"), "document_id")
	if err != nil {
		return 0, domain.Deck{}, err
	}
	if _, err := h.LoadThreadForDeckAction(request.Context(), actor, threadID, true); err != nil {
		return 0, domain.Deck{}, err
	}
	deck, err := h.deps.Content.GetDeck(request.Context(), actor, threadID, deckID, false)
	if err != nil {
		return 0, domain.Deck{}, err
	}
	if deck.ArchivedAt != nil {
		return 0, domain.Deck{}, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if err := h.deps.Content.CanEditDeck(request.Context(), actor, threadID, deck.OwnerAgent); err != nil {
		return 0, domain.Deck{}, err
	}
	return threadID, deck, nil
}

func (h *Handler) handleDeckPinToggle(w http.ResponseWriter, r *http.Request, pin bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, deck, err := h.loadPinnableDeck(r, actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID := deck.ID
	actorAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	now := h.deps.Clock.Now().UTC()
	var pinAt *time.Time
	var pinBy *string
	pinAction := domain.DocumentPinActionUnpin
	msgText := fmt.Sprintf("%s unpinned %q", whoName, deck.Title)
	if pin {
		pinAt = &now
		pinBy = &whoName
		pinAction = domain.DocumentPinActionPin
		msgText = fmt.Sprintf("%s pinned %q", whoName, deck.Title)
	}
	_, rawEventData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:      domain.HumanEventActor(whoName),
		Deck:       true,
		DocumentID: deckID,
		PinAction:  pinAction,
		ThreadID:   threadID,
		Title:      deck.Title,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("encode deck pin event: %w", err))
		return
	}
	mid, err := h.deps.Content.PinDeck(r.Context(), deckID, threadID, pinAt, pinBy, contentapp.DeckSystemEvent{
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

	updated, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(r.Context(), actor, threadID, updated, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) handleSetDeckAudience(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body recipientBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	aud := strings.ToLower(strings.TrimSpace(body.Audience))
	switch aud {
	case "human":
		aud = "human"
	case "agents":
		aud = "agents"
	default:
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid audience value.", "Use 'human' or 'agents'."))
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, false); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, woken, err := h.deps.Content.SetDeckAudience(r.Context(), actor, threadID, deckID, aud)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(r.Context(), actor, threadID, updated, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deckLifecycleResponse{DeckResponse: out, Woken: woken})
}
