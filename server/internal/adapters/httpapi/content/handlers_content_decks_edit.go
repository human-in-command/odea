package content

import (
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// handleEditDeck is PATCH .../decks/{document_id}: it sets or removes the question of a
// deck. The question is the only field a deck takes here.
func (h *Handler) handleEditDeck(w http.ResponseWriter, r *http.Request) {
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
	var body map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	question, err := deckQuestionFromPatch(body)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deck, err := h.deps.Content.SetDeckQuestion(r.Context(), actor, threadID, deckID, question)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(r.Context(), actor, threadID, deck, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deckWrittenResponse{
		DeckResponse:       out,
		HumanSeesChangeNow: h.humanSeesDeckChangeNow(r.Context(), actor, threadID, deck),
		Warnings:           domain.DeckWarnings(deck),
	})
}

// deckQuestionFromPatch reads the body of a deck edit: only "question", a string, or
// null to remove it.
func deckQuestionFromPatch(body map[string]json.RawMessage) (*string, error) {
	for name := range body {
		if name != "question" {
			return nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"A deck edit takes only the 'question' field.",
				"Send {\"question\": \"...\"}, or {\"question\": null} to remove it.",
				apiv3.FieldProblem{Name: name, Problem: "not editable on a deck"},
			)
		}
	}
	raw, ok := body["question"]
	if !ok {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Provide 'question' to edit a deck.",
			"Send {\"question\": \"...\"}, or {\"question\": null} to remove it.",
			apiv3.FieldProblem{Name: "question", Problem: "is required"},
		)
	}
	var q *string
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"The question of a deck is a string, or null to remove it.",
			"Send {\"question\": \"...\"}, or {\"question\": null} to remove it.",
			apiv3.FieldProblem{Name: "question", Problem: "must be a string or null"},
		)
	}
	return q, nil
}
