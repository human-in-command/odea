package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// uiDeckFavoritesResponse lists the favorite panels of a deck after a mark.
type uiDeckFavoritesResponse struct {
	DeckID    int64                   `json:"deck_id"`
	Favorites []int64                 `json:"favorites"`
	Reader    *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

func (h *Handler) handleUISetBlockFavorite(w http.ResponseWriter, r *http.Request) {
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
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body blockFavoriteBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	round, ok := h.readerRound(w, r)
	if !ok {
		return
	}
	deck, err := h.deps.Content.SetBlockFavorite(r.Context(), actor, threadID, blockID, body.Favorite)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, uiDeckFavoritesResponse{
		DeckID:    deck.ID,
		Favorites: favoriteBlockIDs(deck.Blocks),
		Reader:    h.deckReader(r.Context(), actor, deckGesture{threadID: threadID, deckID: deck.ID, round: round}),
	})
}

func favoriteBlockIDs(blocks []domain.Block) []int64 {
	out := []int64{}
	for _, b := range blocks {
		if b.Favorite {
			out = append(out, b.ID)
		}
	}
	return out
}
