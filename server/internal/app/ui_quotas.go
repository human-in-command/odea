package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// ListUIQuotaAccounts returns the tool accounts owned by userID in provider/label/id order.
func (s *UIService) ListUIQuotaAccounts(ctx context.Context, userID int64) ([]ports.UIQuotaAccountRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListUIQuotaAccounts(ctx, userID)
}

// ListUIQuotaWindows returns the quota readings of tool accounts owned by userID.
func (s *UIService) ListUIQuotaWindows(ctx context.Context, userID int64) ([]ports.UIQuotaWindowRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListUIQuotaWindows(ctx, userID)
}

// ListUIQuotaHistory returns recent quota history readings for userID since the given cutoff.
func (s *UIService) ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]ports.UIQuotaHistoryRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListUIQuotaHistory(ctx, userID, since)
}

// ListUIQuotaForecastSeries returns non-flat / gap-boundary quota readings for userID since the given cutoff.
func (s *UIService) ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time) ([]ports.UIQuotaSeriesRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListUIQuotaForecastSeries(ctx, userID, since, domain.QuotaStaleAfter)
}
