package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// WarmHibernateCandidateRow carries the durable state of an open session
// evaluated during RunWarmHibernateTick.
type WarmHibernateCandidateRow struct {
	SessionID                int64
	OwnerUserID              int64
	OwnerLogin               string
	MachineID                int64
	SessionEnded             bool
	LaunchedByAgora          bool
	HasActiveHandoff         bool
	AlreadyRelayed           bool
	HasPendingTerminate      bool
	HasOpenThread            bool
	AbandonedHibernateCount  int
	LastAbandonedHibernateAt *time.Time
	StartedAt                time.Time
	LastMessageAt            *time.Time
	LastActivityMinute       *time.Time
	MetricNature             string
	ContextUsed              *int
	TokensRequestCount       *int
	ActivityCumulativeToks   int64
	Settings                 domain.WarmHibernateSettings
}

// WarmHibernateWorkerRepository is an optional extension on WorkerRepository
// used by RunWarmHibernateTick to load candidate sessions.
type WarmHibernateWorkerRepository interface {
	ListWarmHibernateCandidates(ctx context.Context) ([]WarmHibernateCandidateRow, error)
}
