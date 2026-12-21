package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// ListUIQuotaAccounts returns the tool accounts owned by userID in provider/label/id order.
func (s *Service) ListUIQuotaAccounts(ctx context.Context, userID int64) ([]uiports.UIQuotaAccountRow, error) {
	return s.stores.Quotas.ListUIQuotaAccounts(ctx, userID)
}

// ListUIQuotaWindows returns the quota readings of tool accounts owned by userID.
func (s *Service) ListUIQuotaWindows(ctx context.Context, userID int64) ([]uiports.UIQuotaWindowRow, error) {
	return s.stores.Quotas.ListUIQuotaWindows(ctx, userID)
}

// ListUIQuotaHistory returns recent quota history readings for userID since the given cutoff.
func (s *Service) ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	return s.stores.Quotas.ListUIQuotaHistory(ctx, userID, since)
}

// ListUIQuotaForecastSeries returns non-flat / gap-boundary quota readings for userID since the given cutoff.
func (s *Service) ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaSeriesRow, error) {
	return s.stores.Quotas.ListUIQuotaForecastSeries(ctx, userID, since, domain.QuotaStaleAfter)
}
