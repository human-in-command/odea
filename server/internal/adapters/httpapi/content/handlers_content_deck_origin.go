package content

import (
	"net/http"

	"odea/server/internal/domain"
)

func (h *Handler) originAnswerable(r *http.Request, actor domain.Actor, deck domain.Deck) bool {
	if domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway) != domain.DeckAccessModeRead {
		return false
	}
	th, err := h.deps.Content.RequireThreadReadable(r.Context(), actor, deck.OriginThreadID)
	return err == nil && th.State == domain.ThreadStateOpen
}
