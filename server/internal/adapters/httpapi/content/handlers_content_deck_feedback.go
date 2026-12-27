package content

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// decodeDeckFeedbackRequest reads the feedback body: the action, "send" (its French
// spelling accepted), and the remark the round starts at. "validate" is read as "send":
// a screen left open through an upgrade must not lose an answer.
func decodeDeckFeedbackRequest(w http.ResponseWriter, r *http.Request) (string, *int64, error) {
	var body feedbackBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		return "", nil, err
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	switch action {
	case string(domain.DeckFeedbackActionSend), "envoyer", "validate", "valider":
		action = string(domain.DeckFeedbackActionSend)
	default:
		return "", nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid feedback action.",
			"Use \"send\".",
			apiv3.FieldProblem{Name: "action", Problem: "must be 'send'"},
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

	round, ok := h.readerRound(w, r)
	if !ok {
		return
	}

	read, messageID, err := h.deps.Content.SendDeckFeedback(r.Context(), actor.UserID, contentapp.DeckFeedbackSend{
		Actor: actor, Thread: th, DeckID: deckID, HumanAgentID: humanAgentID, Round: round, SinceRemarkID: sinceRemID,
		Compose: func(deck domain.Deck, remarks []domain.BlockRemark, accessMode string) (string, domain.DocumentEvent) {
			return buildDeckFeedbackMessage(threadID, deck, whoName, remarks, accessMode == domain.DeckAccessModeRead)
		},
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	woken := []string{}
	if messageID != nil {
		h.deps.PublishThreadMessageWakeup(r.Context(), threadID, *messageID, domain.MessageKindSystem)
		woken = h.warnDeckFeedbackReaders(r.Context(), actor, threadID, read)
		h.deps.WakeHibernatedThread(r.Context(), threadID)
	}
	comment := string(domain.DeckFeedbackCommentOf(read))
	out := deckFeedbackActionToJSON(action, deckID, threadID, messageID, comment, woken)
	out.Reader = h.deckReader(r.Context(), actor, deckGesture{threadID: threadID, deckID: deckID})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// closedRound returns the round a feedback or a review exit on the deck closes.
func closedRound(deck domain.Deck) int {
	closed, _ := domain.DeckReviewClose(deck.State, deck.Round)
	return closed
}

// buildDeckFeedbackMessage builds the thread system message of a human sending
// feedback on a deck, with the event data that carries its summary.
func buildDeckFeedbackMessage(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark, readOnly bool) (string, domain.DocumentEvent) {
	shortSummary, detail := BuildFeedbackSummaries(deck, deck.Blocks, remarks, readOnly)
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
		Tally:    eventTally(deck),
		Remarks:  len(remarks),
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

// warnDeckFeedbackReaders leaves the targeted breadcrumbs of a send for the authors
// who do not receive the thread message, and returns who they woke.
func (h *Handler) warnDeckFeedbackReaders(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) []string {
	woken := []string{}
	if h.deps.Content == nil {
		return woken
	}
	if names, err := h.deps.Content.WarnDeckFeedback(ctx, actor, threadID, deck.ID); err == nil {
		woken = append(woken, names...)
	}
	return woken
}

// deckFeedbackActionResponse is the answer of a feedback send or validate. Fields
// follow the sorted JSON names, the order the former map encoder used.
// message_id is null when the action posted no thread message: already_sent then says
// there was nothing new to tell.
type deckFeedbackActionResponse struct {
	Action      domain.DeckFeedbackAction  `json:"action"`
	AlreadySent bool                       `json:"already_sent"`
	Comment     domain.DeckFeedbackComment `json:"comment"`
	DocumentID  int64                      `json:"document_id"`
	MessageID   *int64                     `json:"message_id"`
	Reader      *apiv3.DeckReaderDetail    `json:"reader,omitempty"`
	Resuming    bool                       `json:"resuming"`
	State       domain.DeckFeedbackState   `json:"state"`
	ThreadID    int64                      `json:"thread_id"`
	Woken       []string                   `json:"woken"`
}

func deckFeedbackActionToJSON(action string, deckID, threadID int64, messageID *int64, comment string, woken []string) deckFeedbackActionResponse {
	state := domain.DeckFeedbackStateFiled
	if domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionSend {
		state = domain.DeckFeedbackStateOpen
	}
	return deckFeedbackActionResponse{
		Action:      domain.DeckFeedbackAction(action),
		AlreadySent: messageID == nil,
		Comment:     domain.DeckFeedbackComment(comment),
		DocumentID:  deckID,
		MessageID:   messageID,
		Resuming:    domain.DeckFeedbackAction(action) == domain.DeckFeedbackActionSend,
		State:       state,
		ThreadID:    threadID,
		Woken:       woken,
	}
}
