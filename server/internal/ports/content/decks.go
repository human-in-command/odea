package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeckRepository manages review deck lifecycle, rounds, and pinning.
type DeckRepository interface {
	CreateDeck(ctx context.Context, deck domain.Deck, pinned bool, actorLabel string, now time.Time) (domain.Deck, error)
	GetDeck(ctx context.Context, threadID, deckID int64, includeArchived bool) (domain.Deck, error)
	GetDeckForRound(ctx context.Context, threadID, deckID int64, includeArchived bool, round int) (domain.Deck, []domain.DeckRoundSummary, error)
	ListDecks(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Deck, error)
	AdvanceDeckToNextRound(ctx context.Context, deckID int64) (int, error)
	MarkDeckReady(ctx context.Context, threadID, deckID int64, byAgent int64, bySession *int64, now time.Time) (domain.Deck, int, int, error)
	WithdrawDeckReady(ctx context.Context, threadID, deckID int64) (domain.Deck, int, int, error)
	// RefreshDeckNature sets a deck to decide or to read after the choices its blocks offer.
	RefreshDeckNature(ctx context.Context, deckID int64) error
	// SetDeckArchived writes the archive markers of a deck; nil timestamp and
	// author restore it.
	SetDeckArchived(ctx context.Context, deckID int64, archivedAt *time.Time, archivedBy *string) error
	// SetDeckPinnedForThread writes the pin markers on the deck and on its link to
	// a thread, so a document and the deck backing it never disagree.
	SetDeckPinnedForThread(ctx context.Context, deckID, threadID int64, pinnedAt *time.Time, pinnedBy *string) error
}
