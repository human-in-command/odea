package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// WarmHibernateCancellationRepository checks and cancels sleeping handoffs on
// session termination.
type WarmHibernateCancellationRepository interface {
	// HibernatedHandoffExists reports whether the session sleeps in a hibernated
	// handoff, the only state a wake-up can take.
	HibernatedHandoffExists(ctx context.Context, sessionID int64) (bool, error)
	// AbandonHibernatedHandoff cancels a sleep: the handoff becomes abandoned with
	// the reason it was given, its note stays readable, and no later message wakes
	// the session. It reports false when there was no sleep to cancel.
	AbandonHibernatedHandoff(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
}
