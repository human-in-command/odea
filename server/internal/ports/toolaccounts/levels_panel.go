package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// LevelsPanelRepository reads what the levels panel of the web interface shows
// beside the arbitration itself: past quota measures, latest launches and
// handoffs, and open sessions.
type LevelsPanelRepository interface {
	ListQuotaHistorySince(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.QuotaWindow, error)
	ListRecentLaunches(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelLaunch, error)
	ListRecentHandoffs(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelHandoff, error)
	ListOpenSessionModels(ctx context.Context, ownerUserID int64) ([]domain.LevelsPanelSession, error)
	ListHiddenNewerModels(ctx context.Context, ownerUserID int64) ([]domain.HiddenNewerModel, error)
	HideNewerModel(ctx context.Context, ownerUserID int64, hidden domain.HiddenNewerModel, now time.Time) error
}
