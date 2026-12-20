package app

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubUIQuotasRepo struct {
	ports.UIRepository
	accounts    []ports.UIQuotaAccountRow
	windows     []ports.UIQuotaWindowRow
	history     []ports.UIQuotaHistoryRow
	series      []ports.UIQuotaSeriesRow
	gotStaleArg time.Duration
}

func (s *stubUIQuotasRepo) ListUIQuotaAccounts(context.Context, int64) ([]ports.UIQuotaAccountRow, error) {
	return s.accounts, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaWindows(context.Context, int64) ([]ports.UIQuotaWindowRow, error) {
	return s.windows, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaHistory(context.Context, int64, time.Time) ([]ports.UIQuotaHistoryRow, error) {
	return s.history, nil
}
func (s *stubUIQuotasRepo) ListUIQuotaForecastSeries(_ context.Context, _ int64, _ time.Time, staleAfter time.Duration) ([]ports.UIQuotaSeriesRow, error) {
	s.gotStaleArg = staleAfter
	return s.series, nil
}

func TestUIQuotasService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIQuotasRepo{
		accounts: []ports.UIQuotaAccountRow{{ID: 1, Provider: "anthropic"}},
	}
	svc := NewUIService(repo, ports.NewFakeClock(now), "test")

	accs, err := svc.ListUIQuotaAccounts(context.Background(), 7)
	if err != nil || len(accs) != 1 || accs[0].ID != 1 {
		t.Fatalf("got (%+v, %v)", accs, err)
	}
	if _, err := svc.ListUIQuotaForecastSeries(context.Background(), 7, now.Add(-time.Hour)); err != nil || repo.gotStaleArg != domain.QuotaStaleAfter {
		t.Fatalf("got err=%v stale=%v, want %v", err, repo.gotStaleArg, domain.QuotaStaleAfter)
	}
}
