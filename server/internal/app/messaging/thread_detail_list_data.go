package messaging

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func (s *Service) GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error) {
	if userID <= 0 {
		return "", nil
	}
	return s.stores.ThreadDetailData.GetUserDisplayNameOrLogin(ctx, userID)
}

// GetDetailHumanAgentID returns the first human agent ID belonging to userID.
func (s *Service) GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.stores.ThreadDetailData.GetDetailHumanAgentID(ctx, userID)
}

// GetHumanAgentIDForUser returns the first human agent ID belonging to userID.
func (s *Service) GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.stores.ThreadListViewer.GetHumanAgentIDForUser(ctx, userID)
}

func (s *Service) ListRepoColors(ctx context.Context, userID int64) ([]messagingports.RepoColorRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailData.ListRepoColors(ctx, userID)
}

func (s *Service) ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]messagingports.ThreadGuestRaw, error) {
	return s.stores.ThreadDetailData.ListThreadGuestsRaw(ctx, threadID)
}

func (s *Service) ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadDetailData.ListHibernatedHandoffs(ctx, sessionIDs)
}

func (s *Service) ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error) {
	return s.stores.ThreadDetailData.ListThreadVisibleToNames(ctx, threadID)
}

func (s *Service) ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]messagingports.ThreadPinRow, error) {
	if userID <= 0 || len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadListViewer.ListThreadPinsForUser(ctx, userID, threadIDs)
}

func (s *Service) ListThreadMessageCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadMessageCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadListStats.ListThreadMessageCounts(ctx, threadIDs)
}

func (s *Service) ListThreadOpenRequestCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadCountRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadListStats.ListThreadOpenRequestCounts(ctx, threadIDs)
}

func (s *Service) ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]messagingports.ThreadLastMessageRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadListViewer.ListThreadLastMessagesRaw(ctx, threadIDs, viewerUserID)
}

func (s *Service) ListThreadGoalMessageCounts(ctx context.Context, threadIDs []int64, sinceAts []time.Time) ([]messagingports.ThreadCountRow, error) {
	if len(threadIDs) == 0 || len(threadIDs) != len(sinceAts) {
		return nil, nil
	}
	return s.stores.ThreadListStats.ListThreadGoalMessageCounts(ctx, threadIDs, sinceAts)
}

func (s *Service) ListThreadNextWakeupsRaw(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadListStats.ListThreadNextWakeupsRaw(ctx, threadIDs)
}

// LoadThreadListBundle loads viewer and per-thread list metadata in one round-trip, falling back to individual stores.
func (s *Service) LoadThreadListBundle(ctx context.Context, in messagingports.ThreadListBundleInput) (messagingports.ThreadListBundle, error) {
	if len(in.ThreadIDs) == 0 {
		return messagingports.ThreadListBundle{}, nil
	}
	if s.stores.ThreadListBundle != nil {
		return s.stores.ThreadListBundle.LoadThreadListBundle(ctx, in)
	}
	var out messagingports.ThreadListBundle
	var err error
	if in.ViewerUserID > 0 && s.stores.ThreadListViewer != nil {
		if out.HumanAgentID, err = s.GetHumanAgentIDForUser(ctx, in.ViewerUserID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return messagingports.ThreadListBundle{}, err
		}
		if out.Pins, err = s.ListThreadPinsForUser(ctx, in.ViewerUserID, in.ThreadIDs); err != nil {
			return messagingports.ThreadListBundle{}, err
		}
	}
	if s.stores.ThreadListStats != nil {
		if out.MessageCounts, err = s.ListThreadMessageCounts(ctx, in.ThreadIDs); err != nil {
			return messagingports.ThreadListBundle{}, err
		}
		if out.OpenRequestCounts, err = s.ListThreadOpenRequestCounts(ctx, in.ThreadIDs); err != nil {
			return messagingports.ThreadListBundle{}, err
		}
		if len(in.GoalThreadIDs) > 0 && len(in.GoalThreadIDs) == len(in.GoalSinceAts) {
			if out.GoalMessageCounts, err = s.ListThreadGoalMessageCounts(ctx, in.GoalThreadIDs, in.GoalSinceAts); err != nil {
				return messagingports.ThreadListBundle{}, err
			}
		}
		if out.NextWakeups, err = s.ListThreadNextWakeupsRaw(ctx, in.ThreadIDs); err != nil {
			return messagingports.ThreadListBundle{}, err
		}
	}
	if s.stores.ThreadListViewer != nil {
		if out.LastMessages, err = s.ListThreadLastMessagesRaw(ctx, in.ThreadIDs, in.ViewerUserID); err != nil {
			return messagingports.ThreadListBundle{}, err
		}
	}
	return out, nil
}

func (s *Service) ListThreadTakeovers(ctx context.Context, userID, threadID int64, sessionIDs []int64) ([]domain.SessionTakeover, error) {
	return s.stores.ThreadTakeovers.ListThreadTakeovers(ctx, userID, threadID, sessionIDs)
}

func (s *Service) ListThreadShades(ctx context.Context, userID, threadID int64, sessionIDs []int64) (map[string]int, error) {
	if s.stores.ThreadShades == nil {
		return nil, nil
	}
	return s.stores.ThreadShades.ListThreadShades(ctx, userID, threadID, sessionIDs)
}
