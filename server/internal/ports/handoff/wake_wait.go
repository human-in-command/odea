package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type HibernatedWakeWaitRepository interface {
	RecordHibernatedWakeWait(ctx context.Context, handoffID int64, cause domain.WakeWaitCause, threadID int64, now time.Time) (bool, error)
	ClearHibernatedWakeWait(ctx context.Context, handoffID int64) error
	ListWaitingHibernatedHandoffs(ctx context.Context, ownerUserID int64, limit int) ([]WaitingHibernatedHandoff, error)
}
