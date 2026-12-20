package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ContentDeckReviewRepository handles deck reading watermarks, operator human
// agent resolution, deck review state transitions, and deck system messages.
type ContentDeckReviewRepository interface {
	InsertDeckSystemMessage(ctx context.Context, th domain.ThreadSummary, causedByAgent int64, content, event string, rawEventData []byte, now time.Time) (int64, error)
	UpsertDeckReadFiled(ctx context.Context, userID, deckID int64, comment string, signalled bool, now time.Time) error
	UpsertDeckReadSeen(ctx context.Context, userID, deckID int64, now time.Time) error
	ListOperatorHumanAgentIDs(ctx context.Context, userID int64) ([]int64, error)
	MarkDeckReviewedOnFeedbackSend(ctx context.Context, deckID, threadID int64, now time.Time) error
	MarkDeckReviewedOnReviewExit(ctx context.Context, deckID, threadID int64, now time.Time) error
}
