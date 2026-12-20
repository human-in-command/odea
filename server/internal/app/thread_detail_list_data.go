package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// GetUserDisplayNameOrLogin returns COALESCE(display_name, login) for userID.
func (s *MessagingService) GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error) {
	if userID <= 0 {
		return "", nil
	}
	return s.repo.GetUserDisplayNameOrLogin(ctx, userID)
}

// GetDetailHumanAgentID returns the first human agent ID belonging to userID.
func (s *MessagingService) GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.repo.GetDetailHumanAgentID(ctx, userID)
}

// GetHumanAgentIDForUser returns the first human agent ID belonging to userID.
func (s *MessagingService) GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.repo.GetHumanAgentIDForUser(ctx, userID)
}

// ListRepoColors returns the user's repo color slots and custom hex colors.
func (s *MessagingService) ListRepoColors(ctx context.Context, userID int64) ([]ports.RepoColorRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListRepoColors(ctx, userID)
}

// ListThreadGuestsRaw returns non-revoked gateway rows for threadID.
func (s *MessagingService) ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]ports.ThreadGuestRaw, error) {
	return s.repo.ListThreadGuestsRaw(ctx, threadID)
}

// ListHibernatedHandoffs returns the latest hibernated handoff row per session ID.
func (s *MessagingService) ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]ports.HibernatedHandoffRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListHibernatedHandoffs(ctx, sessionIDs)
}

// ListThreadVisibleToNames returns display names of users able to see a restricted team thread.
func (s *MessagingService) ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error) {
	return s.repo.ListThreadVisibleToNames(ctx, threadID)
}

// ListThreadPinsForUser returns the user's pins and marks on threadIDs.
func (s *MessagingService) ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]ports.ThreadPinRow, error) {
	if userID <= 0 || len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListThreadPinsForUser(ctx, userID, threadIDs)
}

// ListThreadMessageCounts returns visible message counts grouped by thread and author agent.
func (s *MessagingService) ListThreadMessageCounts(ctx context.Context, threadIDs []int64) ([]ports.ThreadMessageCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListThreadMessageCounts(ctx, threadIDs)
}

// ListThreadOpenRequestCounts returns open request counts per thread.
func (s *MessagingService) ListThreadOpenRequestCounts(ctx context.Context, threadIDs []int64) ([]ports.ThreadCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListThreadOpenRequestCounts(ctx, threadIDs)
}

// ListThreadLastMessagesRaw returns the last visible non-confirmed-goal message per thread.
func (s *MessagingService) ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]ports.ThreadLastMessageRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListThreadLastMessagesRaw(ctx, threadIDs, viewerUserID)
}

// ListThreadGoalMessageCounts returns non-system message counts since each thread's goal review time.
func (s *MessagingService) ListThreadGoalMessageCounts(ctx context.Context, threadIDs []int64, sinceAts []time.Time) ([]ports.ThreadCountRow, error) {
	if len(threadIDs) == 0 || len(threadIDs) != len(sinceAts) {
		return nil, nil
	}
	return s.repo.ListThreadGoalMessageCounts(ctx, threadIDs, sinceAts)
}

// ListThreadNextWakeupsRaw returns the next active wakeup per thread.
func (s *MessagingService) ListThreadNextWakeupsRaw(ctx context.Context, threadIDs []int64) ([]ports.ThreadNextWakeupRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListThreadNextWakeupsRaw(ctx, threadIDs)
}
