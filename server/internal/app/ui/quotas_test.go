package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIQuotasRepo struct {
	accounts    []uiports.UIQuotaAccountRow
	windows     []uiports.UIQuotaWindowRow
	history     []uiports.UIQuotaHistoryRow
	series      []uiports.UIQuotaSeriesRow
	machines    []uiports.UIQuotaMachineRow
	gotStaleArg time.Duration
}

func (s *stubUIQuotasRepo) ListUIQuotaAccounts(context.Context, int64) ([]uiports.UIQuotaAccountRow, error) {
	return s.accounts, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaWindows(context.Context, int64) ([]uiports.UIQuotaWindowRow, error) {
	return s.windows, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaMachines(context.Context, int64) ([]uiports.UIQuotaMachineRow, error) {
	return s.machines, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaHistory(context.Context, int64, time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	return s.history, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaForecastSeries(_ context.Context, _ int64, _ time.Time, staleAfter time.Duration) ([]uiports.UIQuotaSeriesRow, error) {
	s.gotStaleArg = staleAfter
	return s.series, nil
}

func TestUIQuotasService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIQuotasRepo{
		accounts: []uiports.UIQuotaAccountRow{{ID: 1, Provider: "anthropic"}},
	}
	svc := NewService(Stores{Quotas: repo}, ports.NewFakeClock(now), "test")

	accs, err := svc.ListUIQuotaAccounts(context.Background(), 7)
	if err != nil || len(accs) != 1 || accs[0].ID != 1 {
		t.Fatalf("got (%+v, %v)", accs, err)
	}
	if _, err := svc.ListUIQuotaForecastSeries(context.Background(), 7, now.Add(-time.Hour)); err != nil || repo.gotStaleArg != domain.QuotaStaleAfter {
		t.Fatalf("got err=%v stale=%v, want %v", err, repo.gotStaleArg, domain.QuotaStaleAfter)
	}
}

func TestUIQuotaMachinesJudgesLivenessAndOrdersSlots(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recent, old := now.Add(-time.Minute), now.Add(-time.Hour)
	repo := &stubUIQuotasRepo{machines: []uiports.UIQuotaMachineRow{
		{MachineID: 1, LastActivityAt: &recent, Installations: []domain.Installation{
			{Accounts: []domain.InstallationAccount{{ToolAccountID: 1, MeasuredAt: &old}}},
		}},
		{MachineID: 2, LastActivityAt: &old, Installations: []domain.Installation{
			{Accounts: []domain.InstallationAccount{{ToolAccountID: 2, MeasuredAt: &recent}}},
		}},
	}}
	svc := NewService(Stores{Quotas: repo}, ports.NewFakeClock(now), "test")

	machines, slots, err := svc.ListUIQuotaMachines(context.Background(), 7, now)
	if err != nil || len(machines) != 2 || !machines[0].Online || machines[1].Online {
		t.Fatalf("machines = %+v, %v", machines, err)
	}
	if len(slots) != 2 || slots[0].ToolAccountID != 2 {
		t.Fatalf("slots = %+v", slots)
	}
}
