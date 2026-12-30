package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// LoadThreadActivity returns the open non-human sessions visible to viewerUserID, their
// spawn actions, and the open threads reached by those sessions, their spawn actions or
// threadIDs.
func (s *Service) LoadThreadActivity(ctx context.Context, viewerUserID int64, threadIDs []int64) (messagingports.ThreadActivity, error) {
	return s.stores.ThreadActivity.LoadThreadActivity(ctx, viewerUserID, threadIDs)
}

func (s *Service) FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadActivity.FilterVisibleOpenThreads(ctx, threadIDs, userID)
}
