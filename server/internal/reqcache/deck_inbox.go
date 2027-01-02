package reqcache

import (
	"context"
	"encoding/json"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type deckInboxKey struct{}

type DeckInboxFacts struct {
	Loaded        bool
	UserID        int64
	DeckIDs       map[int64]bool
	Sources       map[string][][]json.RawMessage
	PreviewBlocks map[int64][]contentports.DeckPreviewBlockRow
	PrepBlocks    map[int64][]domain.Block
}

func WithDeckInbox(ctx context.Context) context.Context {
	return context.WithValue(ctx, deckInboxKey{}, &DeckInboxFacts{})
}

func DeckInboxFrom(ctx context.Context) *DeckInboxFacts {
	c, _ := ctx.Value(deckInboxKey{}).(*DeckInboxFacts)
	return c
}
