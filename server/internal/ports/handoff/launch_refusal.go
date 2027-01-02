package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type LaunchRefusalRepository interface {
	RecordLaunchRefusal(ctx context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error)
	ResolveLaunchRefusalsForHandoff(ctx context.Context, handoffID int64, seenAt time.Time) error
	ResolveLaunchRefusalsForSession(ctx context.Context, sessionID int64, seenAt time.Time) error
}
