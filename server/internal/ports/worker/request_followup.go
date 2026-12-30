package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type RequestFollowupRepository interface {
	RequestFollowupReleasedAt(ctx context.Context) (time.Time, error)
	ListRequestFollowupCandidates(ctx context.Context, releasedAt time.Time) ([]RequestFollowupCandidate, error)
	ClaimRequestFollowupReminder(ctx context.Context, statusID int64, role domain.RequestFollowupRole, now time.Time) (bool, error)
}
