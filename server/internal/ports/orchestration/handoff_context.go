package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// HandoffContextRepository loads the original launch context (root role and
// brief, bypassing intermediate handoffs) used in successor instructions.
type HandoffContextRepository interface {
	ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error)
}

// HandoffReminderRepository persists handoff-note reminder signals and atomic
// reminder claims.
type HandoffReminderRepository interface {
	RecordHandoffNoteSignal(ctx context.Context, handoffID, breadcrumbID int64) error
	ListHandoffNoteReminderCandidates(ctx context.Context) ([]domain.HandoffNoteReminderCandidate, error)
	ClaimHandoffNoteReminder(ctx context.Context, handoffID int64, now, graceDueAt time.Time) (domain.Handoff, bool, error)
}
