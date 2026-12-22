package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

var errStoreDown = errors.New("store down")

// failingFailoverRepo is the failover stub with one read made to fail.
type failingFailoverRepo struct {
	*failoverStubWorkerRepo
	fail string
}

func (r *failingFailoverRepo) stores() Stores {
	s := r.failoverStubWorkerRepo.stores()
	s.Actions, s.CreditArbitration, s.CreditRescue, s.ProjectMarks = r, r, r, r
	return s
}

func (r *failingFailoverRepo) err(read string) error {
	if r.fail == read {
		return errStoreDown
	}
	return nil
}

func (r *failingFailoverRepo) ListProviderLastLaunches(ctx context.Context, owner int64) ([]domain.ProviderLastLaunch, error) {
	if err := r.err("last launches"); err != nil {
		return nil, err
	}
	return r.failoverStubWorkerRepo.ListProviderLastLaunches(ctx, owner)
}

func (r *failingFailoverRepo) ListOpenSessionsForArbitration(ctx context.Context, owner int64) ([]domain.ArbitrationSession, error) {
	if err := r.err("open sessions"); err != nil {
		return nil, err
	}
	return r.failoverStubWorkerRepo.ListOpenSessionsForArbitration(ctx, owner)
}

func (r *failingFailoverRepo) ListRecentCreditSwitches(ctx context.Context, owner int64, since time.Time) ([]domain.RecentCreditSwitch, error) {
	if err := r.err("recent switches"); err != nil {
		return nil, err
	}
	return r.failoverStubWorkerRepo.ListRecentCreditSwitches(ctx, owner, since)
}

func (r *failingFailoverRepo) ListInventoryChoicesByMachine(ctx context.Context, machine int64) ([]domain.InventoryChoice, error) {
	if err := r.err("inventory choices"); err != nil {
		return nil, err
	}
	return r.failoverStubWorkerRepo.ListInventoryChoicesByMachine(ctx, machine)
}

func (r *failingFailoverRepo) CountLaterThreadLaunches(ctx context.Context, owner, thread int64, role string, since time.Time, exclude int64) (int, error) {
	if err := r.err("later launches"); err != nil {
		return 0, err
	}
	return r.failoverStubWorkerRepo.CountLaterThreadLaunches(ctx, owner, thread, role, since, exclude)
}

func (r *failingFailoverRepo) FindSpawnActionForSession(ctx context.Context, session, machine int64, key string) (domain.Action, error) {
	if err := r.err("spawn action"); err != nil {
		return domain.Action{}, err
	}
	return r.failoverStubWorkerRepo.FindSpawnActionForSession(ctx, session, machine, key)
}

func (r *failingFailoverRepo) LoadMarkedProjects(ctx context.Context, owner int64) (*domain.ProjectIndex, error) {
	if err := r.err("project marks"); err != nil {
		return nil, err
	}
	return r.failoverStubWorkerRepo.LoadMarkedProjects(ctx, owner)
}

// #1728: a failed read switches nothing, ends nothing and says nothing; the
// next pass picks the session up again.
func TestCreditFailoverWaitsOnAFailedRead(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, read := range []string{
		"last launches", "open sessions", "recent switches", "inventory choices",
		"later launches", "spawn action", "project marks",
	} {
		t.Run(read, func(t *testing.T) {
			base, eph := failoverScenario(now)
			// A local account: the open sessions are read for it.
			base.accounts[1] = append(base.accounts[1], domain.ToolAccount{ID: 4, OwnerUserID: 1, Provider: "ollama", BillingTier: domain.BillingTierLocal})
			repo := &failingFailoverRepo{failoverStubWorkerRepo: base, fail: read}
			svc := newTestService(failoverStubTx{}, repo.stores(), nil, eph, &failoverStubClock{now: now}, logger, DefaultConfig())

			if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
				t.Fatalf("RunCreditFailoverTick: %v", err)
			}
			if len(repo.actions) != 0 || len(repo.handoffs) != 0 || repo.sysMsgs != 0 {
				t.Fatalf("decided despite the failed read: actions %+v, %d handoffs, %d lines", repo.actions, len(repo.handoffs), repo.sysMsgs)
			}

			repo.fail = ""
			if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
				t.Fatalf("next pass: %v", err)
			}
			if len(repo.actions) != 1 || repo.actions[0].Type != domain.ActionTypeSessionSpawn {
				t.Fatalf("the next pass must switch the session, got %+v", repo.actions)
			}
		})
	}
}

// A rescue that keeps failing to read is abandoned once the deadline is more
// than an hour old, and kept up to then.
func TestSweepHandoffs_AbandonsTheHandoffLongPastItsDeadline(t *testing.T) {
	handoff := expiredNoteHandoff(9, domain.HandoffTriggerAuto)
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{handoff})
	rescuer := &fakeExpiredHandoffRescuer{err: domain.ReadFailed(errStoreDown)}
	svc.SetExpiredHandoffRescuer(rescuer)

	limit := handoff.DueAt.Add(domain.HandoffUnreadRescueMax)
	n, _, err := svc.sweepHandoffs(context.Background(), limit)
	if err != nil || n != 0 || len(repo.abandon) != 0 {
		t.Fatalf("one hour past the deadline the handoff is kept: n=%d abandon=%v err=%v", n, repo.abandon, err)
	}

	n, _, err = svc.sweepHandoffs(context.Background(), limit.Add(time.Second))
	if err != nil || n != 1 || len(repo.abandon) != 1 || repo.abandon[0] != 9 {
		t.Fatalf("past one hour the handoff is abandoned: n=%d abandon=%v err=%v", n, repo.abandon, err)
	}
	if len(rescuer.calls) != 2 {
		t.Fatalf("the rescue is still tried before abandoning, got %v", rescuer.calls)
	}
}

// A rescue that could not read is retried, not an abandoned handoff.
func TestSweepHandoffs_KeepsTheHandoffOnAFailedRead(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(9, domain.HandoffTriggerAuto)})
	rescuer := &fakeExpiredHandoffRescuer{err: domain.ReadFailed(errStoreDown)}
	svc.SetExpiredHandoffRescuer(rescuer)

	n, _, err := svc.sweepHandoffs(context.Background(), now)
	if err != nil {
		t.Fatalf("sweepHandoffs: %v", err)
	}
	if n != 0 || len(repo.abandon) != 0 {
		t.Fatalf("handoff abandoned on a failed read: n=%d abandon=%v", n, repo.abandon)
	}

	rescuer.err, rescuer.rescued = nil, true
	n, _, err = svc.sweepHandoffs(context.Background(), now)
	if err != nil || n != 1 || len(rescuer.calls) != 2 {
		t.Fatalf("the next pass must rescue it: n=%d calls=%v err=%v", n, rescuer.calls, err)
	}
}
