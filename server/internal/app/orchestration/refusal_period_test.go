package orchestration

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type periodQuotaRepo struct {
	orchestrationports.QuotaArbitrationRepository
	existing []domain.QuotaWindow
	written  []domain.QuotaWindow
}

func (r *periodQuotaRepo) ListQuotasByOwner(context.Context, int64) ([]domain.QuotaWindow, error) {
	return r.existing, nil
}

func (r *periodQuotaRepo) UpsertQuota(_ context.Context, _ int64, w domain.QuotaWindow) (domain.QuotaWindow, error) {
	r.written = append(r.written, w)
	return w, nil
}

func TestReadingAppliesThePeriodToRefusals(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	now := start.Add(time.Hour)
	end := start.Add(7 * 24 * time.Hour)
	full, later := 100.0, now.Add(time.Minute)
	refusal := func(window string, at time.Time) domain.QuotaWindow {
		return domain.QuotaWindow{ToolAccountID: 7, WindowName: window, Utilization: &full,
			ResetsAt: &later, MeasuredAt: at, Source: domain.QuotaSourceOutOfCredit}
	}
	reading := ConnectorToolAccountInput{Quotas: []ConnectorToolAccountQuotaInput{
		{Window: "week", ResetsAt: &end, StartsAt: &start},
	}}
	run := func(existing ...domain.QuotaWindow) (*periodQuotaRepo, []domain.QuotaWindow, bool) {
		repo := &periodQuotaRepo{existing: existing}
		s := &Service{stores: Stores{Quotas: repo}}
		saved, lifted, err := s.persistToolAccountQuotas(context.Background(), domain.Actor{UserID: 1},
			reading, domain.ToolAccount{ID: 7}, "", now)
		if err != nil {
			t.Fatal(err)
		}
		return repo, saved, lifted
	}

	repo, saved, lifted := run(refusal("week", start.Add(-time.Minute)), refusal("5h", start.Add(-time.Minute)))
	if !lifted || len(repo.written) != 2 || len(saved) != 1 {
		t.Fatalf("older refusals: lifted %v, written %+v", lifted, repo.written)
	}
	for _, w := range repo.written {
		if w.Utilization != nil {
			t.Errorf("window %s still has a share", w.WindowName)
		}
	}

	repo, saved, lifted = run(refusal("week", start.Add(time.Minute)))
	if lifted || len(repo.written) != 0 || len(saved) != 1 || saved[0].Utilization == nil {
		t.Fatalf("refusal of the period: lifted %v, written %+v, saved %+v", lifted, repo.written, saved)
	}

	pause := domain.AdvanceAccountBackoff(nil, "quota exceeded", start.Add(-time.Hour), nil)
	caps, unpaused := liftPause(domain.WriteAccountBackoff(nil, &pause), reading.Quotas, now)
	if !unpaused || domain.ReadAccountBackoff(caps) != nil {
		t.Errorf("older pause not lifted: %s", caps)
	}
}
