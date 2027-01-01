package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type LevelsPanelRepository interface {
	ListQuotaHistorySince(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.QuotaWindow, error)
	ListRecentLaunches(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelLaunch, error)
	ListRecentHandoffs(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelHandoff, error)
	ListOpenSessionModels(ctx context.Context, ownerUserID int64) ([]domain.LevelsPanelSession, error)
	ListHiddenNewerModels(ctx context.Context, ownerUserID int64) ([]domain.HiddenNewerModel, error)
	HideNewerModel(ctx context.Context, ownerUserID int64, hidden domain.HiddenNewerModel, now time.Time) error
}
