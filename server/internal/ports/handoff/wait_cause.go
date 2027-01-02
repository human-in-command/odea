package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type HandoffWaitCauseRepository interface {
	RecordHandoffWaitCause(ctx context.Context, handoffID int64, cause domain.HandoffWaitCause, since time.Time) error
}
