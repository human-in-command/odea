package runtime

import (
	"context"

	"odea/server/internal/domain"
)

type ConnectorTelemetryRepository interface {
	GetSessionTokenBaseline(ctx context.Context, sessionID int64) (*domain.SessionTokenBaseline, error)
	UpsertSessionMetrics(ctx context.Context, rec domain.SessionMetricRecord) error
	ListSessionMeasures(ctx context.Context, sessionIDs []int64) ([]domain.SessionMeasure, error)
	UpsertActivityMinute(ctx context.Context, rec domain.ActivityMinuteRecord) error
	UpsertServedWelcome(ctx context.Context, sw domain.ServedWelcome) (domain.ServedWelcome, error)
}
