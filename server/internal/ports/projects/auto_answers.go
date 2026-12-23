package projects

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ProjectAutoAnswers stores a project's automatic answer threshold and counts the
// figures that go with it. An empty threshold means "same as global".
type ProjectAutoAnswers interface {
	GetGlobalAutoAnswerSetting(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error)
	GetProjectAutoAnswerSetting(ctx context.Context, repoID int64) (domain.AutoAnswerSetting, error)
	// SetProjectAutoAnswerThreshold stores the threshold; the time of the last
	// change moves only when the value changes.
	SetProjectAutoAnswerThreshold(ctx context.Context, ownerUserID, repoID int64, threshold domain.AutoAnswerThreshold, now time.Time) error
	// CountProjectAutoAnswerFigures counts what the owner chose on the project's
	// cards at or above minConfidence that they answered themselves.
	CountProjectAutoAnswerFigures(ctx context.Context, ownerUserID, repoID int64, minConfidence int) (domain.AutoAnswerFigures, error)
}
