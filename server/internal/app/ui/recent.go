package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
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
func (s *Service) ListSilentCandidates(ctx context.Context, userID int64, now time.Time, thresholdMin int) ([]UISilentCandidate, error) {
	rows, err := s.stores.Recent.ListSilentSessionCandidates(ctx, userID)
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
func (s *Service) GetLastVisibleMessageID(ctx context.Context, userID int64) (int64, error) {
	return s.stores.Recent.GetLastVisibleMessageID(ctx, userID)
}

// ListRecentMessages returns up to 200 visible messages since the given timestamp or afterID.
func (s *Service) ListRecentMessages(ctx context.Context, userID int64, since *time.Time, afterID *int64) ([]uiports.UIRecentMessageRow, error) {
	if since == nil && afterID == nil {
		return nil, nil
	}
	return s.stores.Recent.ListRecentMessages(ctx, userID, since, afterID)
}

// ListRecentDeliveries returns delivery receipts for userID's sessions since the given cutoff.
func (s *Service) ListRecentDeliveries(ctx context.Context, userID int64, since time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	return s.stores.Recent.ListRecentDeliveries(ctx, userID, since)
}

// ListOpenNonHumanSessionIDs returns open non-human session IDs owned by userID in ascending ID order.
func (s *Service) ListOpenNonHumanSessionIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.stores.PresenceActivity.ListOpenNonHumanSessionIDs(ctx, userID)
}

// ListPersistedUserActivity returns the latest persisted login or human message timestamp per user ID.
func (s *Service) ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error) {
	if len(userIDs) == 0 {
		return map[int64]time.Time{}, nil
	}
	return s.stores.PresenceActivity.ListPersistedUserActivity(ctx, userIDs)
}

// ListLastHumanMessages returns the latest non-system human message timestamp per user ID,
// scoped to threadID when positive or across threads visible to viewerUserID otherwise.
func (s *Service) ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error) {
	if len(userIDs) == 0 {
		return map[int64]time.Time{}, nil
	}
	return s.stores.PresenceActivity.ListLastHumanMessages(ctx, viewerUserID, userIDs, threadID)
}
