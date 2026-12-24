package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIHistoryLivesRepository interface {
	ListLifeSessions(ctx context.Context, userID int64, since, until time.Time) ([]domain.LifeSession, error)
	ListLifeHandoffs(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.LifeHandoff, error)
	ListLifeResumes(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.LifeResume, error)
	ListLifeEfforts(ctx context.Context, sessionIDs []int64, since, until time.Time) ([]domain.LifeEffort, error)
}
