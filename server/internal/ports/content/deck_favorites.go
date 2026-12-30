package content

import (
	"context"

	"odea/server/internal/domain"
)

type DeckFavoriteRepository interface {
	ReplaceDeckFavorites(ctx context.Context, deckID int64, marks []domain.FavoriteMark) error
}
