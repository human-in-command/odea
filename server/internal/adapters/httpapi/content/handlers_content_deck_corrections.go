package content

import (
	"net/http"

	"odea/server/internal/domain"
)

func (h *Handler) deckWithCorrections(r *http.Request, actor domain.Actor, threadID, deckID int64, requestedRound int) (domain.Deck, domain.Deck, []domain.DeckRoundSummary, int, error) {
	deck, live, rounds, served, err := h.deckForRoundRead(r, actor, threadID, deckID, requestedRound)
	if err != nil || actor.Kind != domain.ActorOperator || served > 0 {
		return deck, live, rounds, served, err
	}
	err = h.deps.Content.MarkDeckCorrections(r.Context(), actor, threadID, &deck)
	return deck, live, rounds, served, err
}
