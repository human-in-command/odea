package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type QuestionExpiryRepository interface {
	ListDueQuestionExpiries(ctx context.Context, now time.Time, limit int) ([]int64, error)
	ExpireQuestion(ctx context.Context, messageID int64, now time.Time) (domain.QuestionExpiry, bool, error)
}
