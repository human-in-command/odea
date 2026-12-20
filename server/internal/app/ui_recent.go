package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// UISilentCandidate is one open session that is not waiting on a human and
// has been silent for at least thresholdMin minutes.
type UISilentCandidate struct {
	ThreadID      int64
	Subject       string
	SessionID     int64
	Code          string
	Handle        string
	Role          *string
	SilentMin     int
	LastMessageAt *time.Time
}

// ListSilentCandidates loads open sessions for userID and returns those that are
// not awaiting a human reply and have been silent for at least thresholdMin minutes.
func (s *UIService) ListSilentCandidates(ctx context.Context, userID int64, now time.Time, thresholdMin int) ([]UISilentCandidate, error) {
	if userID <= 0 {
		return []UISilentCandidate{}, nil
	}
	rows, err := s.repo.ListSilentSessionCandidates(ctx, userID)
	if err != nil {
		return nil, err
	}
	candidates := make([]UISilentCandidate, 0)
	for _, r := range rows {
		if r.WaitingHuman {
			continue
		}
		ref := r.StartedAt
		if r.JoinedAt != nil && r.JoinedAt.After(ref) {
			ref = *r.JoinedAt
		}
		if r.LastMessageAt != nil && r.LastMessageAt.After(ref) {
			ref = *r.LastMessageAt
		}
		if r.LastHumanAt != nil && r.LastHumanAt.After(ref) {
			ref = *r.LastHumanAt
		}
		silentMin := int(now.Sub(ref).Minutes())
		if silentMin < thresholdMin {
			continue
		}
		candidates = append(candidates, UISilentCandidate{
			ThreadID:      r.ThreadID,
			Subject:       r.Subject,
			SessionID:     r.SessionID,
			Code:          r.Code,
			Handle:        r.Handle,
			Role:          r.Role,
			SilentMin:     silentMin,
			LastMessageAt: r.LastMessageAt,
		})
	}
	return candidates, nil
}

// GetLastVisibleMessageID returns the highest non-deleted message ID visible to userID.
func (s *UIService) GetLastVisibleMessageID(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	return s.repo.GetLastVisibleMessageID(ctx, userID)
}

// ListRecentMessages returns up to 200 visible messages since the given timestamp or afterID.
func (s *UIService) ListRecentMessages(ctx context.Context, userID int64, since *time.Time, afterID *int64) ([]ports.UIRecentMessageRow, error) {
	if userID <= 0 || (since == nil && afterID == nil) {
		return nil, nil
	}
	return s.repo.ListRecentMessages(ctx, userID, since, afterID)
}

// ListRecentDeliveries returns delivery receipts for userID's sessions since the given cutoff.
func (s *UIService) ListRecentDeliveries(ctx context.Context, userID int64, since time.Time) ([]ports.UIRecentDeliveryRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListRecentDeliveries(ctx, userID, since)
}

// ListOpenNonHumanSessionIDs returns open non-human session IDs owned by userID in ascending ID order.
func (s *UIService) ListOpenNonHumanSessionIDs(ctx context.Context, userID int64) ([]int64, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOpenNonHumanSessionIDs(ctx, userID)
}

// ListPersistedUserActivity returns the latest persisted login or human message timestamp per user ID.
func (s *UIService) ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error) {
	if len(userIDs) == 0 {
		return map[int64]time.Time{}, nil
	}
	return s.repo.ListPersistedUserActivity(ctx, userIDs)
}

// ListLastHumanMessages returns the latest non-system human message timestamp per user ID,
// scoped to threadID when positive or across threads visible to viewerUserID otherwise.
func (s *UIService) ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error) {
	if len(userIDs) == 0 {
		return map[int64]time.Time{}, nil
	}
	return s.repo.ListLastHumanMessages(ctx, viewerUserID, userIDs, threadID)
}
