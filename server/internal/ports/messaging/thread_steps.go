package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadStepRepository interface {
	ListThreadSteps(ctx context.Context, threadID int64) ([]domain.ThreadStep, error)
	ReplaceThreadSteps(ctx context.Context, threadID int64, plan domain.ThreadStepsPlan) ([]domain.ThreadStep, error)
}
