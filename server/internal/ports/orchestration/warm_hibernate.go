package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// WarmHibernateHandoffRepository persists warm hibernation note deposit and
// atomic on-demand wake transitions.
type WarmHibernateHandoffRepository interface {
	UpdateHandoffNoteAndHibernate(ctx context.Context, handoffID int64, noteText string, depositedAt time.Time) (domain.Handoff, error)
	ListHibernatedHandoffIDsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) ([]int64, error)
	// ListHibernatedHandoffIDsForSessionLine is the hibernated handoffs, in the
	// thread, of the session and of every successor it relayed to.
	ListHibernatedHandoffIDsForSessionLine(ctx context.Context, threadID, sessionID int64) ([]int64, error)
	ClaimHibernatedHandoffForLaunch(ctx context.Context, handoffID int64, dueAt time.Time) (domain.Handoff, error)
	SetHandoffLaunchAction(ctx context.Context, handoffID, actionID int64) (domain.Handoff, error)
	PostHandoffStageLines(ctx context.Context, predecessorSessionID int64, content string, eventData []byte, now time.Time) ([]domain.HandoffTransferredThread, error)
}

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
