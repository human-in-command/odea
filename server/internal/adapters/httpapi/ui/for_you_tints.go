package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// forYouTints is what the screen needs to shade the authors of the questions,
// nil without one. A failed read only costs the shades.
func (h *Handler) forYouTints(ctx context.Context, userID int64, questions []ForYouQuestionJSON) *apiv3.ThreadTints {
	var codes []string
	for _, q := range questions {
		if q.AuthorSessionCode != nil {
			codes = append(codes, *q.AuthorSessionCode)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	var list []domain.SessionTakeover
	if h.deps.ListSessionTakeovers != nil {
		var err error
		if list, err = h.deps.ListSessionTakeovers(ctx, userID, codes); err != nil && h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "for you takeovers unread", "error", err)
		}
	}
	slots, colors := h.loadRepoColorSlots(ctx, userID)
	return &apiv3.ThreadTints{Colors: colors, Slots: slots, Takeovers: httpx.TakeoversByCode(list)}
}
