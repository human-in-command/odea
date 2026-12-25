package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) listAsRead(ctx context.Context, rows []DeckInboxRow, toReview map[int64]int) (map[int64]httpx.DeckPreview, map[int64]domain.Deck, error) {
	decks := make([]domain.Deck, 0, len(rows))
	for _, r := range rows {
		if r.ArchivedAt == nil {
			decks = append(decks, domain.Deck{ID: r.ID, ThreadID: r.ThreadID, State: r.DeckState, Round: r.Round, Audience: r.Audience})
		}
	}
	read, err := h.deps.Content.VersionsReadUnderADraft(ctx, decks)
	if err != nil {
		return nil, nil, err
	}
	previews := make(map[int64]httpx.DeckPreview, len(read))
	for i := range rows {
		r := &rows[i]
		past, ok := read[r.ID]
		if !ok {
			continue
		}
		r.Title, r.Question, r.Nature = past.Title, past.Question, past.Nature
		r.LiveBlocks, r.BlockUpdatedAt = len(past.Blocks), r.ReadyAt
		toReview[r.ID] = domain.OpenChoices(past.Blocks)
		previews[r.ID] = h.deps.Content.DeckPreviewOf(past.Blocks)
	}
	return previews, read, nil
}

func (it DeckInboxItem) unreadVersion() bool {
	r := it.row
	version := r.Round
	if r.DeckState == "draft" {
		version--
	}
	if version <= 1 || r.DeckState == "reviewed" || it.state == "filed" || r.Audience == "agents" || domain.DeckAnswered(r.DeckState, r.Round, r.AnsweredRound) {
		return false
	}
	return r.OpenedAt == nil || (r.ReadyAt != nil && r.OpenedAt.Before(*r.ReadyAt))
}
