package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type WarmHibernateCancellationRepository interface {
	// Hibernated is the only sleep a wake-up can take.
	HibernatedHandoffExists(ctx context.Context, sessionID int64) (bool, error)
	DepositedHandoffExists(ctx context.Context, sessionID int64) (bool, error)
	// Its note stays readable, and no later message wakes the session.
	AbandonHibernatedHandoff(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
	AbandonDepositedHandoff(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
}
