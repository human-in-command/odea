package worker

import (
	"context"
	"testing"
	"time"

	workerports "odea/server/internal/ports/worker"
)

type wakeWaitWarmHibernateRepo struct {
	workerports.LockRepository
}

func (wakeWaitWarmHibernateRepo) WithAdvisoryLock(ctx context.Context, _ int64, fn func(context.Context) error) (bool, error) {
	return true, fn(ctx)
}

func (wakeWaitWarmHibernateRepo) ListWarmHibernateCandidates(context.Context) ([]workerports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

type wakeWaitCountingOrchestrator struct {
	fakeWarmHibernateOrchestrator
	calls int
	woken int
}

func (o *wakeWaitCountingOrchestrator) RetryWaitingHibernatedHandoffs(context.Context) (int, error) {
	o.calls++
	return o.woken, nil
}

func TestRunWarmHibernateTick_RetriesWaitingHibernatedHandoffs(t *testing.T) {
	now := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	repo := wakeWaitWarmHibernateRepo{}
	svc := NewService(nil, Stores{
		Locks:         repo,
		WarmHibernate: repo,
	}, nil, nil, &stubClock{now: now}, nil, DefaultConfig())
	orch := &wakeWaitCountingOrchestrator{woken: 2}
	svc.SetWarmHibernateOrchestrator(orch, orch, orch)

	effects, err := svc.RunWarmHibernateTick(context.Background())
	if err != nil {
		t.Fatalf("RunWarmHibernateTick: %v", err)
	}
	if orch.calls != 1 {
		t.Fatalf("RetryWaitingHibernatedHandoffs calls = %d, want 1", orch.calls)
	}
	if effects != 2 {
		t.Fatalf("effects = %d, want 2", effects)
	}
}
