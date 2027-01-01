package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type ConnectorTelemetryRepository interface {
	ListSessionMeasures(ctx context.Context, sessionIDs []int64) ([]domain.SessionMeasure, error)
	GetUserAutoSuccessorConfig(ctx context.Context, userID int64) (domain.UserAutoSuccessorConfig, error)
}
