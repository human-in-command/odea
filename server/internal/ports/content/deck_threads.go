package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeckPolicyInfo holds the deck and origin-thread metadata required to evaluate
// multi-thread attachment and detachment rules.
type DeckPolicyInfo struct {
	DeckID            int64
	Title             string
	Audience          string
	ArchivedAt        *time.Time
	OwnerAgent        int64
	OriginThread      domain.ThreadDeckPolicy
	AttachedThreadIDs []int64
}

// DeckThreadRepository manages multi-thread document attachments (deck_threads).
type DeckThreadRepository interface {
	ResolveDeckID(ctx context.Context, rawID int64) (int64, error)
	ResolveLegacyDocumentDeckID(ctx context.Context, legacyDocID int64) (int64, error)
	GetThreadDeckPolicy(ctx context.Context, threadID int64, now time.Time) (domain.ThreadDeckPolicy, error)
	GetDeckPolicyInfo(ctx context.Context, deckID int64, now time.Time) (DeckPolicyInfo, error)
	AttachDeckToThread(ctx context.Context, link domain.DeckThreadLink) (bool, error)
	UpdateDeckAudience(ctx context.Context, deckID int64, audience string) (bool, error)
	UpdateDeckThreadAccessMode(ctx context.Context, deckID, threadID int64, accessMode string) (bool, error)
	DetachDeckFromThread(ctx context.Context, deckID, threadID int64) (bool, error)
	ListDeckThreads(ctx context.Context, deckID int64) ([]domain.DeckThreadLink, error)
	ListVisibleDeckThreadsBulk(ctx context.Context, userID int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error)
	GetDeckThreadLink(ctx context.Context, deckID, threadID int64) (domain.DeckThreadLink, error)
	GetDeckThreadLinkForShare(ctx context.Context, deckID, threadID int64) (domain.DeckThreadLink, error)
	GetDeckThreadLinkForUpdate(ctx context.Context, deckID, threadID int64) (domain.DeckThreadLink, error)
}
