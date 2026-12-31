package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AutoAnswerRepository interface {
	// Candidates only: the domain rule still decides.
	ListAutoAnswerCandidates(ctx context.Context, createdBefore time.Time, limit int) ([]int64, error)
	// Locks the card, its thread and the thresholds, and re-reads the facts before decide runs.
	// Returns false when nothing was left to answer.
	SendAutoAnswerTx(ctx context.Context, requestID int64, decide func(domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool)) (domain.AutoAnswerSent, bool, error)
}
