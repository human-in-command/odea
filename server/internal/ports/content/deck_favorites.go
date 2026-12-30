package content

import (
	"context"

	"odea/server/internal/domain"
)

// DeckFavoriteRepository writes the favorite marks of a deck; reading the deck
// reads them.
type DeckFavoriteRepository interface {
	// ReplaceDeckFavorites rewrites all the marks of a deck, under the deck's lock.
	ReplaceDeckFavorites(ctx context.Context, deckID int64, marks []domain.FavoriteMark) error
}
