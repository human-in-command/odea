package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type HandoffNoteCancellationRepository interface {
	SilentlyCancelPendingHandoffNotes(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (int64, error)
}

type AutoHandoffNoticeClearer interface {
	ClearAutoHandoffNotice(ctx context.Context, sessionID int64) error
}
