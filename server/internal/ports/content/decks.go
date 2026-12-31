package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeckReadRepository reads review decks and round summaries.
type DeckReadRepository interface {
	GetDeck(ctx context.Context, threadID, deckID int64, includeArchived bool) (domain.Deck, error)
	GetDeckForRound(ctx context.Context, threadID, deckID int64, includeArchived bool, round int) (domain.Deck, []domain.DeckRoundSummary, error)
	ListDecks(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Deck, error)
	AnsweredDecks(ctx context.Context, deckIDs []int64) (map[int64]bool, error)
}

type DeckBulkReadRepository interface {
	// ListDeckTurnFacts reads, for many decks at once, the live blocks (with their resolved
	// choices) and the open remarks that decide the turn; the caller applies the rule.
	ListDeckTurnFacts(ctx context.Context, deckIDs []int64) (map[int64]domain.Deck, error)
	ListDeckPreparationBlocks(ctx context.Context, deckIDs []int64) (map[int64][]domain.Block, error)
	ListVersionsRead(ctx context.Context, rounds map[int64]int) (map[int64]domain.Deck, error)
	ListDeckSends(ctx context.Context, deckIDs []int64) (map[int64][]domain.DeckSend, error)
}

type DeckVersion struct {
	State domain.DeckState
	Round int
	Seen  domain.DeckVersionOpened
}

// DeckLifecycleRepository creates decks and advances ready/round lifecycle states.
type DeckLifecycleRepository interface {
	CreateDeck(ctx context.Context, deck domain.Deck, pinned bool, actorLabel string, now time.Time) (domain.Deck, error)
	AdvanceDeckToNextRound(ctx context.Context, deckID int64) (int, error)
	LockDeckVersion(ctx context.Context, deckID int64) (DeckVersion, error)
	RedeliverDeck(ctx context.Context, deckID, byAgent int64, bySession *int64, now time.Time) error
	MarkDeckReady(ctx context.Context, threadID, deckID int64, byAgent int64, bySession *int64, now time.Time) (domain.Deck, int, int, error)
	WithdrawDeckReady(ctx context.Context, threadID, deckID int64) (domain.Deck, int, int, error)
}

// DeckMetadataRepository updates deck nature, archive, and thread pin markers.
type DeckMetadataRepository interface {
	// RefreshDeckNature sets a deck to decide or to read after the choices its blocks offer.
	RefreshDeckNature(ctx context.Context, deckID int64) error
	// SetDeckQuestion writes what the deck asks; nil removes it.
	SetDeckQuestion(ctx context.Context, deckID int64, question *string) error
	// SetDeckArchived writes the archive markers of a deck; nil timestamp and
	// author restore it.
	SetDeckArchived(ctx context.Context, deckID int64, archivedAt *time.Time, archivedBy *string) error
	// SetDeckPinnedForThread writes the pin markers on the deck and on its link to
	// a thread, so a document and the deck backing it never disagree.
	SetDeckPinnedForThread(ctx context.Context, deckID, threadID int64, pinnedAt *time.Time, pinnedBy *string) error
	SetDeckReviewedForThread(ctx context.Context, deckID, threadID int64, reviewedAt time.Time) error
}
