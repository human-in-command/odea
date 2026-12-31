package handoff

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
