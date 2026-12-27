package ui

import (
	"context"

	"odea/server/internal/domain"
)

func (h *Handler) LoadDeckReaders(ctx context.Context, userID int64, deckIDs []int64) (map[int64]domain.DeckReader, error) {
	items, err := h.LoadDeckInboxItems(ctx, userID, h.deps.Clock.Now().UTC(), nil, deckIDs, domain.DeckInboxScopeReader)
	if err != nil {
		return nil, err
	}
	readers := make(map[int64]domain.DeckReader, len(items))
	for _, it := range items {
		readers[it.row.ID] = it.reader
	}
	return readers, nil
}
