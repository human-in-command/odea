package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type QuestionTimingRepository interface {
	CountOpenQuestionTiming(ctx context.Context, threadID, sessionID int64, now, expiredSince time.Time, replaces []int64) (domain.QuestionOpenCounts, error)
}
