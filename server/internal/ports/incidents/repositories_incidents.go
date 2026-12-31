package incidents

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type IncidentRepository interface {
	SessionScopedIncidentRepository
	InsertIncidents(ctx context.Context, incidents []domain.ConnectorIncident) ([]domain.ConnectorIncident, error)
	ListIncidents(ctx context.Context, filter domain.IncidentFilter) ([]domain.ConnectorIncident, error)
	CountRecentSessionIncidents(ctx context.Context, since time.Time, kinds []string) ([]domain.SessionIncidentCount, error)
	HasRecentStuckAlert(ctx context.Context, sessionID int64, reason string, since time.Time) (bool, error)
	FindReportedSession(ctx context.Context, machineID, number int64, reference string) (*domain.IncidentSession, error)
}

// Optional: implementations enforce at most one incident per (session_id, kind), atomically.
type SessionScopedIncidentRepository interface {
	InsertIncidentIfAbsentForSession(ctx context.Context, inc domain.ConnectorIncident) (*domain.ConnectorIncident, bool, error)
}

type IncidentMetrics interface {
	IncConnectorIncident(kind, severity string)
	IncStuckSession(reason string)
}
