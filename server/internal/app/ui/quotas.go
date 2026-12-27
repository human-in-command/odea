package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (s *Service) ListUIQuotaAccounts(ctx context.Context, userID int64) ([]uiports.UIQuotaAccountRow, error) {
	return s.stores.Quotas.ListUIQuotaAccounts(ctx, userID)
}

func (s *Service) ListUIQuotaWindows(ctx context.Context, userID int64) ([]uiports.UIQuotaWindowRow, error) {
	return s.stores.Quotas.ListUIQuotaWindows(ctx, userID)
}

func (s *Service) ListUIQuotaSlots(ctx context.Context, userID int64) ([]domain.InstallationAccount, error) {
	return s.stores.Quotas.ListUIQuotaSlots(ctx, userID)
}

func (s *Service) ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	return s.stores.Quotas.ListUIQuotaHistory(ctx, userID, since)
}

func (s *Service) ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaSeriesRow, error) {
	return s.stores.Quotas.ListUIQuotaForecastSeries(ctx, userID, since, domain.QuotaStaleAfter)
}
