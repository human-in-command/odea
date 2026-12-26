package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (s *Service) GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error) {
	return s.stores.OverviewSessions.GetOverviewFirstMessageAt(ctx, userID)
}

func (s *Service) ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]uiports.UIOverviewSeriesBucket, error) {
	if buckets <= 0 || bucketMin <= 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewWindowSeriesBuckets(ctx, userID, windowStart, buckets, bucketMin)
}

func (s *Service) ListRepoColorSlots(ctx context.Context, userID int64) ([]uiports.UIRepoColorSlot, error) {
	return s.stores.OverviewSessions.ListRepoColorSlots(ctx, userID)
}

func (s *Service) ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]uiports.UIOverviewSessionRow, error) {
	return s.stores.OverviewSessions.ListOverviewSessions(ctx, userID, now, presenceCut, windowStart, allTime)
}

func (s *Service) ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewSessionAncestors(ctx, sessionIDs)
}

func (s *Service) ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewSessionThreadCounts(ctx, userID, sessionIDs, windowStart, recentCutoff, allTime)
}

// ListOverviewHumans returns human agents owned by userID.
func (s *Service) ListOverviewHumans(ctx context.Context, userID int64) ([]uiports.UIOverviewHumanRow, error) {
	return s.stores.OverviewActors.ListOverviewHumans(ctx, userID)
}

// ListOverviewHumanThreadCounts returns per-thread message counts for human agents in the window.
func (s *Service) ListOverviewHumanThreadCounts(ctx context.Context, agentIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewActors.ListOverviewHumanThreadCounts(ctx, agentIDs, windowStart, recentCutoff)
}

func (s *Service) ListOverviewActiveGuests(ctx context.Context, userID int64) ([]uiports.UIOverviewGuestRow, error) {
	return s.stores.OverviewActors.ListOverviewActiveGuests(ctx, userID)
}

// ListHumanThreadParticipations returns current thread_participants pairs for human agentIDs.
func (s *Service) ListHumanThreadParticipations(ctx context.Context, agentIDs []int64) ([]uiports.UIHumanThreadParticipation, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewActors.ListHumanThreadParticipations(ctx, agentIDs)
}

func (s *Service) ListOverviewGuestVolumes(ctx context.Context, agentIDs, threadIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 || len(agentIDs) != len(threadIDs) {
		return nil, nil
	}
	return s.stores.OverviewActors.ListOverviewGuestVolumes(ctx, agentIDs, threadIDs, windowStart, recentCutoff)
}

func (s *Service) ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	if len(sessionIDs) == 0 || buckets <= 0 {
		return nil, nil
	}
	return s.stores.OverviewWork.ListOverviewSessionWorkBuckets(ctx, sessionIDs, windowStart, buckets)
}

func (s *Service) ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewLauncherNode, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewWork.ListOverviewLauncherNodes(ctx, sessionIDs)
}

func (s *Service) LoadOverviewSessionsBundle(ctx context.Context, req uiports.UIOverviewSessionsBundleRequest) (uiports.UIOverviewSessionsBundle, error) {
	if s == nil || s.stores.OverviewWork == nil {
		return uiports.UIOverviewSessionsBundle{}, nil
	}
	bundle, err := s.stores.OverviewWork.LoadOverviewSessionsBundle(ctx, req)
	if err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	if len(bundle.SessionExtras) > 0 {
		if bundle.RequestedLevels == nil {
			bundle.RequestedLevels = make(map[int64]string)
			for _, extra := range bundle.SessionExtras {
				if level := domain.ParseActionLaunchLevel(extra.Parameters); level != "" {
					bundle.RequestedLevels[extra.SessionID] = level
				}
			}
		}
		if bundle.SessionProjects == nil && bundle.OwnerProjectIndex != nil && req.UserID > 0 {
			bundle.SessionProjects = make(map[int64]domain.ProjectIndexRepo, len(bundle.SessionExtras))
			for _, extra := range bundle.SessionExtras {
				if p, ok := resolveSessionProjectForUser(extra.Input, extra.MachineOwner, req.UserID, bundle.OwnerProjectIndex); ok {
					bundle.SessionProjects[extra.SessionID] = p
				}
			}
		}
	}
	return bundle, nil
}
