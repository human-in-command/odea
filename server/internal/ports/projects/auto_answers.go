package projects

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// An empty threshold means the same as the global one.
type ProjectAutoAnswers interface {
	GetGlobalAutoAnswerSetting(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error)
	GetProjectAutoAnswerSetting(ctx context.Context, repoID int64) (domain.AutoAnswerSetting, error)
	// The time of the last change moves only when the value changes.
	SetProjectAutoAnswerThreshold(ctx context.Context, ownerUserID, repoID int64, threshold domain.AutoAnswerThreshold, now time.Time) error
	CountProjectAutoAnswerFigures(ctx context.Context, ownerUserID, repoID int64, minConfidence int) (domain.AutoAnswerFigures, error)
}
