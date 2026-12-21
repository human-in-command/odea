package ui

import (
	"context"
	"errors"
)

// LoadVisibleThread loads visibility metadata for a thread via the configured messaging bridge.
func (h *Handler) LoadVisibleThread(ctx context.Context, userID, threadID int64) (ThreadMeta, error) {
	if h.deps.LoadVisibleThread == nil {
		return ThreadMeta{}, errors.New("messaging service not configured")
	}
	return h.deps.LoadVisibleThread(ctx, userID, threadID)
}
