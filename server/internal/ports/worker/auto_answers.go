package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// AutoAnswerRepository reads the cards that may be answered automatically and
// writes their answer.
type AutoAnswerRepository interface {
	// ListAutoAnswerCandidates lists the pending cards posted before
	// createdBefore whose person has a threshold on. The rule still decides.
	ListAutoAnswerCandidates(ctx context.Context, createdBefore time.Time, limit int) ([]int64, error)
	// SendAutoAnswerTx locks the card, its thread and the thresholds, reads the
	// facts again and writes the answer only if decide still says so. It reports
	// false when nothing left.
	SendAutoAnswerTx(ctx context.Context, requestID int64, decide func(domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool)) (domain.AutoAnswerSent, bool, error)
}
