package ui

import (
	"context"
	"log/slog"
	"slices"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type writtenDocumentJSON struct {
	ID       int64                    `json:"id"`
	State    domain.ForYouItemState   `json:"state"`
	Comment  *domain.DeckInboxComment `json:"comment"`
	SeenAt   *string                  `json:"seen_at"`
	OpenedAt *string                  `json:"opened_at"`
	FiledAt  *string                  `json:"filed_at"`
	Reader   apiv3.DeckReaderSummary  `json:"reader"`
}

func (h *Handler) writtenDocuments(ctx context.Context, userID int64, ids []int64) []writtenDocumentJSON {
	items, err := h.LoadDeckInboxItems(ctx, userID, h.deps.Clock.Now().UTC(), nil, ids, domain.DeckInboxScopeAll)
	if err != nil {
		logger := h.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.ErrorContext(ctx, "read documents after write", "error", err)
		return nil
	}
	known, _ := orderKnownDeckItems(ids, slices.DeleteFunc(items, DeckInboxItem.inPreparation))
	out := make([]writtenDocumentJSON, 0, len(known))
	for _, it := range known {
		listed := it.listedJSON()
		out = append(out, writtenDocumentJSON{
			ID: listed.ID, State: listed.State, Comment: listed.Comment,
			SeenAt: listed.SeenAt, OpenedAt: listed.OpenedAt, FiledAt: listed.FiledAt,
			Reader: *listed.Reader,
		})
	}
	return out
}
