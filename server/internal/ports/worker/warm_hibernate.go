package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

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

type WarmHibernateRepository interface {
	ListWarmHibernateCandidates(ctx context.Context) ([]WarmHibernateCandidateRow, error)
}
