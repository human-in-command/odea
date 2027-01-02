package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Reads the root launch context, not the immediate predecessor's, so intermediate handoffs are skipped.
type HandoffContextRepository interface {
	ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error)
}

type HandoffReminderRepository interface {
	RecordHandoffNoteSignal(ctx context.Context, handoffID, breadcrumbID int64) error
	ListHandoffNoteReminderCandidates(ctx context.Context) ([]domain.HandoffNoteReminderCandidate, error)
	ClaimHandoffNoteReminder(ctx context.Context, handoffID int64, now, graceDueAt time.Time) (domain.Handoff, bool, error)
	GetActiveHandoffsBySessions(ctx context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error)
}
