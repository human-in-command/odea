package ui

import (
	"cmp"
	"context"
	"slices"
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

func (s *Service) ListUIQuotaMachines(ctx context.Context, userID int64, now time.Time) ([]domain.MachineSnapshot, []domain.InstallationAccount, error) {
	rows, err := s.stores.Quotas.ListUIQuotaMachines(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	machines := make([]domain.MachineSnapshot, 0, len(rows))
	var slots []domain.InstallationAccount
	for _, row := range rows {
		liveness := domain.MachineLiveness{ConnectorSeenAt: row.LastActivityAt}
		machines = append(machines, domain.MachineSnapshot{
			ID:            row.MachineID,
			Name:          row.Name,
			Online:        domain.IsMachineOnline(liveness, now, domain.MachineConnectorWindow, domain.MachineSessionWindow),
			Installations: row.Installations,
			Observed:      row.Observed,
			Choices:       row.Choices,
		})
		for _, inst := range row.Installations {
			slots = append(slots, inst.Accounts...)
		}
	}
	slices.SortStableFunc(slots, newestSlotFirst)
	return machines, slots, nil
}

func newestSlotFirst(a, b domain.InstallationAccount) int {
	var left, right time.Time
	if a.MeasuredAt != nil {
		left = *a.MeasuredAt
	}
	if b.MeasuredAt != nil {
		right = *b.MeasuredAt
	}
	return cmp.Or(right.Compare(left), cmp.Compare(a.InstallationID, b.InstallationID))
}

func (s *Service) ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	return s.stores.Quotas.ListUIQuotaHistory(ctx, userID, since)
}

func (s *Service) ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaSeriesRow, error) {
	return s.stores.Quotas.ListUIQuotaForecastSeries(ctx, userID, since, domain.QuotaStaleAfter)
}
