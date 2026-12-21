package messaging

import (
	"context"
	"time"

	messagingports "odea/server/internal/ports/messaging"
)

// GetUserDisplayNameOrLogin returns COALESCE(display_name, login) for userID.
func (s *Service) GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error) {
	if userID <= 0 {
		return "", nil
	}
	return s.stores.ThreadDetailList.GetUserDisplayNameOrLogin(ctx, userID)
}

// GetDetailHumanAgentID returns the first human agent ID belonging to userID.
func (s *Service) GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.stores.ThreadDetailList.GetDetailHumanAgentID(ctx, userID)
}

// GetHumanAgentIDForUser returns the first human agent ID belonging to userID.
func (s *Service) GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.stores.ThreadDetailList.GetHumanAgentIDForUser(ctx, userID)
}

// ListRepoColors returns the user's repo color slots and custom hex colors.
func (s *Service) ListRepoColors(ctx context.Context, userID int64) ([]messagingports.RepoColorRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListRepoColors(ctx, userID)
}

// ListThreadGuestsRaw returns non-revoked gateway rows for threadID.
func (s *Service) ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]messagingports.ThreadGuestRaw, error) {
	return s.stores.ThreadDetailList.ListThreadGuestsRaw(ctx, threadID)
}

// ListHibernatedHandoffs returns the latest hibernated handoff row per session ID.
func (s *Service) ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListHibernatedHandoffs(ctx, sessionIDs)
}

// ListThreadVisibleToNames returns display names of users able to see a restricted team thread.
func (s *Service) ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error) {
	return s.stores.ThreadDetailList.ListThreadVisibleToNames(ctx, threadID)
}

// ListThreadPinsForUser returns the user's pins and marks on threadIDs.
func (s *Service) ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]messagingports.ThreadPinRow, error) {
	if userID <= 0 || len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadPinsForUser(ctx, userID, threadIDs)
}

// ListThreadMessageCounts returns visible message counts grouped by thread and author agent.
func (s *Service) ListThreadMessageCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadMessageCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadMessageCounts(ctx, threadIDs)
}

// ListThreadOpenRequestCounts returns open request counts per thread.
func (s *Service) ListThreadOpenRequestCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadOpenRequestCounts(ctx, threadIDs)
}

// ListThreadLastMessagesRaw returns the last visible non-confirmed-goal message per thread.
func (s *Service) ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]messagingports.ThreadLastMessageRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadLastMessagesRaw(ctx, threadIDs, viewerUserID)
}

// ListThreadGoalMessageCounts returns non-system message counts since each thread's goal review time.
func (s *Service) ListThreadGoalMessageCounts(ctx context.Context, threadIDs []int64, sinceAts []time.Time) ([]messagingports.ThreadCountRow, error) {
	if len(threadIDs) == 0 || len(threadIDs) != len(sinceAts) {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadGoalMessageCounts(ctx, threadIDs, sinceAts)
}

// ListThreadNextWakeupsRaw returns the next active wakeup per thread.
func (s *Service) ListThreadNextWakeupsRaw(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailList.ListThreadNextWakeupsRaw(ctx, threadIDs)
}
