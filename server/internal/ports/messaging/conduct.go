package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// GovernanceConductRepository persists decisions, breadcrumbs, conduct queries,
// and recipient reachability checks.
type GovernanceConductRepository interface {
	CreateDecision(ctx context.Context, d domain.Decision) (domain.Decision, error)
	CreateBreadcrumb(ctx context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error)
	ListRecentMessagesForConduct(ctx context.Context, threadID int64, limit int) ([]domain.ConductRecentMessage, error)
	CountNonSystemMessagesSince(ctx context.Context, threadID int64, since time.Time) (int, error)
	ListOpenHumanQuestions(ctx context.Context, threadID int64, humanAgentIDs []int64) ([]domain.OpenHumanQuestion, error)
	ComputeRecipientsStatus(ctx context.Context, recipients []domain.RecipientTarget, now time.Time) ([]domain.RecipientStatus, error)
}

// ReminderReader reads what the write-time thread reminders are decided on.
type ReminderReader interface {
	ListPinnedDocFreshness(ctx context.Context, threadID int64) ([]domain.PinnedDocFreshness, error)
	CountGoalRemindersSince(ctx context.Context, threadID int64, since time.Time) (int, error)
	AnsweredAuthorType(ctx context.Context, threadID int64, messageID *int64) (string, error)
}
