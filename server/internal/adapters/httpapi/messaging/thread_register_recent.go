package messaging

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
)

// threadDetailRegisterLines is how many register lines the thread read shows.
const threadDetailRegisterLines = 50

// queryRecentThreadRegister returns the latest register lines of a thread, in
// the order they were written, and how many the register holds. When the
// latest lines cannot be located, it returns none rather than older ones.
func (h *Handler) queryRecentThreadRegister(ctx context.Context, actor domain.Actor, threadID int64) ([]threadDecisionResponse, int) {
	if h.deps.Messaging == nil || threadID <= 0 {
		return []threadDecisionResponse{}, 0
	}
	after, err := h.deps.Messaging.RecentThreadDecisionsCursor(ctx, threadID, threadDetailRegisterLines)
	if err != nil {
		h.deps.Logger.WarnContext(ctx, "read recent thread register", slog.Int64("thread_id", threadID), slog.Any("error", err))
		return []threadDecisionResponse{}, 0
	}
	if after == 0 {
		return h.queryThreadDecisions(ctx, actor, threadID, threadDetailRegisterLines)
	}
	items, total, _ := h.queryThreadDecisionsPage(ctx, actor, threadID, after, threadDetailRegisterLines)
	return items, total
}
