package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type uiDeckFavoritesResponse struct {
	DeckID    int64                   `json:"deck_id"`
	Favorites []int64                 `json:"favorites"`
	Reader    *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

func (h *Handler) handleUISetBlockFavorite(writer http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(request.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body blockFavoriteBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	round, ok := h.readerRound(writer, request)
	if !ok {
		return
	}
	deck, err := h.deps.Content.SetBlockFavorite(request.Context(), actor, threadID, blockID, body.Favorite)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, uiDeckFavoritesResponse{
		DeckID:    deck.ID,
		Favorites: favoriteBlockIDs(deck.Blocks),
		Reader:    h.deckReader(request.Context(), actor, deckGesture{threadID: threadID, deckID: deck.ID, round: round}),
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
