package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type HandoffLaunchFallbackRepository interface {
	GetHandoffForLaunchRetry(ctx context.Context, handoffID, expectedActionID int64) (domain.Handoff, error)
	RepointHandoffFallbackLaunch(ctx context.Context, handoffID, newActionID int64, parameters []byte, dueAt time.Time) (domain.Handoff, error)
	RestoreHibernatedHandoff(ctx context.Context, handoffID int64, parameters []byte) (domain.Handoff, error)
	UpdateHandoffParameters(ctx context.Context, handoffID int64, parameters []byte) error
}

type LaunchRefusalRepository interface {
	RecordLaunchRefusal(ctx context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error)
	ResolveLaunchRefusalsForHandoff(ctx context.Context, handoffID int64, seenAt time.Time) error
	ResolveLaunchRefusalsForSession(ctx context.Context, sessionID int64, seenAt time.Time) error
}
