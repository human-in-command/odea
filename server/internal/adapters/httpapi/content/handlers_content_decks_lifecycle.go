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
	var body doneBody
	if r.Body != nil && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes)
	}
	done := body.Done || body.LegacyDone

	th, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID = deck.ID
	actorAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	round, ok := h.readerRound(w, r)
	if !ok {
		return
	}
	if done && actor.Kind == domain.ActorOperator {
		deck, err = h.deps.Content.DeckOnScreen(r.Context(), actor, threadID, deck, round)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	effectiveMode, myRemarks, tells, err := h.deckArchivePrecheck(r.Context(), actor, threadID, deck, actorAgentID, done)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	now := h.deps.Clock.Now().UTC()
	msgIDPtr, err := h.applyDeckArchive(r.Context(), deckArchiveParams{
		Actor:         actor,
		Thread:        th,
		Deck:          deck,
		ThreadID:      threadID,
		DeckID:        deckID,
		ActorAgentID:  actorAgentID,
		WhoName:       whoName,
		MyRemarks:     myRemarks,
		Silent:        !tells,
		EffectiveMode: effectiveMode,
		Done:          done,
		Now:           now,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if msgIDPtr != nil {
		h.deps.PublishThreadMessageWakeup(r.Context(), threadID, *msgIDPtr, domain.MessageKindSystem)
	}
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
	woken := []string{}
	if done && tells && actor.Kind == domain.ActorOperator {
		if names, werr := h.deps.Content.WarnDeckEnd(r.Context(), actor, threadID, deckID, &deck); werr == nil {
			woken = append(woken, names...)
		}
		if msgIDPtr != nil {
			h.deps.WakeHibernatedThread(r.Context(), threadID)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, deckLifecycleResponse{DeckResponse: out, Woken: woken})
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
	if err := h.deps.Content.CanEditDeck(r.Context(), actor, deck.OwnerAgent); err != nil {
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

func (h *Handler) handleDeckPinToggle(w http.ResponseWriter, r *http.Request, pin bool) {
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
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID = deck.ID
	if deck.ArchivedAt != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first."))
		return
	}
	if err := h.deps.Content.CanEditDeck(r.Context(), actor, deck.OwnerAgent); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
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
	if aud == "" {
		aud = strings.ToLower(strings.TrimSpace(body.LegacyAudience))
	}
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
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID = deck.ID
	if deck.Nature == "decide" && aud == "agents" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "A review deck to decide always targets the human.", "Keep audience as 'human'."))
		return
	}
	if _, err := h.deps.Content.SetDeckAudience(r.Context(), deck.ID, aud); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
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
	woken := []string{}
	if deck.Audience != aud {
		toAgents := aud == "agents"
		title := deck.Title
		if name, werr := h.deps.Content.WarnAgent(r.Context(), actor, threadID, deck.OwnerAgent, deck.CreatedSession, func(who, subject string) string {
			return domain.LineDeckReclassified(who, title, toAgents, deckID, threadID, subject)
		}); werr == nil && name != "" {
			woken = append(woken, name)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, deckLifecycleResponse{DeckResponse: out, Woken: woken})
}

// deckArchiveParams carries everything the archive gesture records: the actor, the
// deck, and the remarks a human leaves when closing a review.
type deckArchiveParams struct {
	Actor         domain.Actor
	Thread        domain.ThreadSummary
	Deck          domain.Deck
	ThreadID      int64
	DeckID        int64
	ActorAgentID  int64
	WhoName       string
	MyRemarks     []domain.BlockRemark
	Silent        bool // filing has nothing to tell: no message
	EffectiveMode string
	Done          bool
	Now           time.Time
}

// applyDeckArchive records the archive in one transaction: the whole review exit
// when a human closes the deck, the archive markers and their system message
// otherwise. It returns the message id to publish, if any.
func (h *Handler) applyDeckArchive(ctx context.Context, p deckArchiveParams) (*int64, error) {
	if p.Done && p.Actor.Kind == domain.ActorOperator {
		content, eventData, emit := BuildDeckReviewExitMessage(p.Thread.ID, p.Deck, p.WhoName, p.MyRemarks)
		emit = emit && !p.Silent
		msgID, _, exitErr := h.deps.Content.FinalizeDeckReviewExit(
			ctx, p.Actor.UserID, p.Thread, p.Deck, p.ActorAgentID, content, eventData, emit, p.EffectiveMode,
		)
		if exitErr != nil {
			return nil, exitErr
		}
		return msgID, nil
	}
	if err := h.deps.Content.CanEditDeck(ctx, p.Actor, p.Deck.OwnerAgent); err != nil {
		return nil, err
	}
	_, rawEventData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:         domain.HumanEventActor(p.WhoName),
		ArchiveAction: domain.DocumentArchiveActionArchive,
		Deck:          true,
		DocumentID:    p.DeckID,
		ThreadID:      p.ThreadID,
		Title:         p.Deck.Title,
	})
	if err != nil {
		return nil, fmt.Errorf("encode deck archive event: %w", err)
	}
	mid, err := h.deps.Content.ArchiveDeck(ctx, p.ThreadID, p.DeckID, &p.Now, &p.WhoName, contentapp.DeckSystemEvent{
		CausedByAgent: p.ActorAgentID,
		Content:       fmt.Sprintf("%s archived %q", p.WhoName, p.Deck.Title),
		EventData:     rawEventData,
		Now:           p.Now,
	})
	if err != nil {
		return nil, err
	}
	return &mid, nil
}

// deckArchivePrecheck applies the domain refusals of the archive gesture and loads
// the remarks a review exit must carry, and whether it has anything to tell.
func (h *Handler) deckArchivePrecheck(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, actorAgentID int64, done bool) (string, []domain.BlockRemark, bool, error) {
	if done && actor.Kind == domain.ActorOperator {
		if ref := domain.CanEditAttachedDeck(domain.EditAttachedDeckInput{
			IsOrigin:               deck.IsOrigin,
			AccessMode:             deck.AccessMode,
			OriginHasActiveGateway: deck.OriginHasActiveGateway,
			OriginThreadID:         deck.OriginThreadID,
		}); ref != nil {
			return "", nil, false, ref
		}
	} else {
		if ref := domain.CanArchiveDeckInThread(deck.IsOrigin, deck.OriginThreadID); ref != nil {
			return "", nil, false, ref
		}
	}
	if err := h.deps.Content.CanEditDeck(ctx, actor, deck.OwnerAgent); err != nil {
		return "", nil, false, err
	}
	effectiveMode := domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway)
	if !done || actor.Kind != domain.ActorOperator {
		return effectiveMode, nil, true, nil
	}
	humanIDs := h.LoadOperatorHumanAgentIDs(ctx, actor.UserID, actorAgentID)
	myRemarks, tells, err := h.deps.Content.DeckExit(ctx, actor, deck, threadID, humanIDs)
	if err != nil {
		return "", nil, false, err
	}
	return effectiveMode, myRemarks, tells, nil
}
