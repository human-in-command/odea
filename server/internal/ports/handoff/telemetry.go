package handoff

import (
	"context"

	"odea/server/internal/domain"
)

// ConnectorTelemetryRepository reads the stored session measures and the
// auto-successor preferences the automatic handoff decides from.
type ConnectorTelemetryRepository interface {
	// ListSessionMeasures reads the stored measures of the given sessions.
	ListSessionMeasures(ctx context.Context, sessionIDs []int64) ([]domain.SessionMeasure, error)
	GetUserAutoSuccessorConfig(ctx context.Context, userID int64) (domain.UserAutoSuccessorConfig, error)
}
