package reqcache

import (
	"context"
	"encoding/json"
)

type deckInboxKey struct{}

type DeckInboxFacts struct {
	Loaded  bool
	UserID  int64
	DeckIDs map[int64]bool
	Sources map[string][][]json.RawMessage
}

func WithDeckInbox(ctx context.Context) context.Context {
	return context.WithValue(ctx, deckInboxKey{}, &DeckInboxFacts{})
}

func DeckInboxFrom(ctx context.Context) *DeckInboxFacts {
	c, _ := ctx.Value(deckInboxKey{}).(*DeckInboxFacts)
	return c
}
