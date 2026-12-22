package content

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// decodeDeckFeedbackRequest reads the feedback body: the action ("send" or
// "validate", their French spellings accepted) and the remark the round starts at.
func decodeDeckFeedbackRequest(w http.ResponseWriter, r *http.Request) (string, *int64, error) {
	var body struct {
		Action           string `json:"action"`
		SinceRemarkID    *int64 `json:"since_remark_id"`
		LegacySinceRemID *int64 `json:"depuis_remarque_id"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		return "", nil, err
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	switch action {
	case string(domain.DeckFeedbackActionSend), "envoyer":
		action = string(domain.DeckFeedbackActionSend)
	case string(domain.DeckFeedbackActionValidate), "valider":
		action = string(domain.DeckFeedbackActionValidate)
	default:
		return "", nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid feedback action.",
			"Use \"send\" or \"validate\".",
			apiv3.FieldProblem{Name: "action", Problem: "must be 'send' or 'validate'"},
		)
	}
	sinceRemID := body.SinceRemarkID
	if sinceRemID == nil {
		sinceRemID = body.LegacySinceRemID
	}
	return action, sinceRemID, nil
}

func (h *Handler) handleUIDeckFeedback(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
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
	action, sinceRemID, err := decodeDeckFeedbackRequest(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	th, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true)
	if err != nil {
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
	humanAgentID, _, whoName, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	humanIDs := h.LoadOperatorHumanAgentIDs(r.Context(), actor.UserID, humanAgentID)
	myRemarks, rErr := h.feedbackRemarks(r.Context(), actor, deck.ID, threadID, humanIDs, sinceRemID)
	if rErr != nil {
		httpx.WriteError(w, r, h.deps.Logger, rErr)
		return
	}
	effectiveMode := domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway)

	comment := string(domain.DeckFeedbackCommentRead)
	if domain.DeckNature(deck.Nature) == domain.DeckNatureDecide {
		comment = string(domain.DeckFeedbackCommentDecided)
	}

	var msgIDPtr *int64
	if domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionSend {
		content, eventData := buildDeckFeedbackMessage(threadID, deck, whoName, myRemarks)
		msgIDPtr, err = h.deps.Content.SendDeckFeedback(
			r.Context(), actor.UserID, th, threadID, deck, humanAgentID, content, eventData, effectiveMode,
		)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	} else {
		// Validate & file: keep open human remarks unresolved so the author sees them,
		// emit the feedback summary when remarks exist (read and decide), and file the deck.
		content, eventData, emit := BuildDeckReviewExitMessage(th.ID, deck, whoName, myRemarks)
		var exitErr error
		msgIDPtr, comment, exitErr = h.deps.Content.FinalizeDeckReviewExit(
			r.Context(), actor.UserID, th, deck, humanAgentID, content, eventData, emit, effectiveMode,
		)
		if exitErr != nil {
			httpx.WriteError(w, r, h.deps.Logger, exitErr)
			return
		}
	}

	if msgIDPtr != nil {
		h.deps.PublishThreadMessageWakeup(r.Context(), threadID, *msgIDPtr, domain.MessageKindSystem)
	}
	woken := h.warnDeckFeedbackReaders(r.Context(), actor, threadID, deck, action, msgIDPtr != nil)
	h.deps.WakeHibernatedThread(r.Context(), threadID)
	httpx.WriteJSON(w, http.StatusOK, deckFeedbackActionToJSON(action, deckID, threadID, msgIDPtr, comment, woken))
}

// feedbackRemarks returns the remarks a feedback carries: the server round when the
// request names no starting remark, the remarks after it for a request that still does.
func (h *Handler) feedbackRemarks(ctx context.Context, actor domain.Actor, deckID, threadID int64, humanIDs []int64, sinceRemID *int64) ([]domain.BlockRemark, error) {
	if sinceRemID == nil {
		return h.deps.Content.DeckRoundRemarks(ctx, actor, deckID, threadID, humanIDs)
	}
	return h.LoadOpenHumanDeckRemarks(ctx, deckID, threadID, humanIDs, sinceRemID)
}

// closedRound returns the round a feedback or a review exit on the deck closes.
func closedRound(deck domain.Deck) int {
	closed, _ := domain.DeckReviewClose(deck.State, deck.Round)
	return closed
}

// buildDeckFeedbackMessage builds the thread system message of a human sending
// feedback on a deck, with the event data that carries its summary.
func buildDeckFeedbackMessage(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark) (string, domain.DocumentEvent) {
	shortSummary, detail := BuildFeedbackSummaries(deck, deck.Blocks, remarks)
	eventData := domain.DocumentEvent{
		Actor:      domain.HumanEventActor(whoName),
		Deck:       true,
		Detail:     detail,
		DocumentID: deck.ID,
		Feedback:   true,
		// Round is the round the feedback closes: the round history dates it there (#136,
		// #1915: a draft above round 1 closes the previous round)
		Round:    closedRound(deck),
		Summary:  shortSummary,
		ThreadID: threadID,
		Title:    deck.Title,
	}
	head := fmt.Sprintf("%s sent feedback on %q", whoName, deck.Title)
	if shortSummary != "" {
		head += fmt.Sprintf(" (%s)", shortSummary)
	}
	head += fmt.Sprintf(" — odea deck read %d %d", threadID, deck.ID)
	content := head
	if detail != "" {
		content = head + "\n" + detail
	}
	return content, eventData
}

// warnDeckFeedbackReaders leaves the targeted breadcrumbs of a deck review
// validate or send, and returns who they woke.
func (h *Handler) warnDeckFeedbackReaders(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, action string, posted bool) []string {
	woken := []string{}
	if h.deps.Content == nil {
		return woken
	}
	if domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionValidate {
		if names, err := h.deps.Content.WarnDeckEnd(ctx, actor, threadID, deck.ID); err == nil {
			woken = append(woken, names...)
		}
	} else if !posted {
		if names, err := h.deps.Content.WarnDeckFeedback(ctx, actor, threadID, deck.ID, false); err == nil {
			woken = append(woken, names...)
		}
	} else if !deck.IsOrigin {
		if names, err := h.deps.Content.WarnDeckFeedback(ctx, actor, threadID, deck.ID, true); err == nil {
			woken = append(woken, names...)
		}
	}
	return woken
}

// deckFeedbackActionResponse is the answer of a feedback send or validate. Fields
// follow the sorted JSON names, the order the former map encoder used.
// message_id is null when the action posted no thread message.
type deckFeedbackActionResponse struct {
	Action     domain.DeckFeedbackAction  `json:"action"`
	Comment    domain.DeckFeedbackComment `json:"comment"`
	DocumentID int64                      `json:"document_id"`
	MessageID  *int64                     `json:"message_id"`
	Resuming   bool                       `json:"resuming"`
	State      domain.DeckFeedbackState   `json:"state"`
	ThreadID   int64                      `json:"thread_id"`
	Woken      []string                   `json:"woken"`
}

func deckFeedbackActionToJSON(action string, deckID, threadID int64, messageID *int64, comment string, woken []string) deckFeedbackActionResponse {
	state := domain.DeckFeedbackStateFiled
	if domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionSend {
		state = domain.DeckFeedbackStateOpen
	}
	return deckFeedbackActionResponse{
		Action:     domain.DeckFeedbackAction(action),
		Comment:    domain.DeckFeedbackComment(comment),
		DocumentID: deckID,
		MessageID:  messageID,
		Resuming:   domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionSend,
		State:      state,
		ThreadID:   threadID,
		Woken:      woken,
	}
}
