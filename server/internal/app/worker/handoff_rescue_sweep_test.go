package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type fakeExpiredHandoffRescuer struct {
	calls   []int64
	rescued bool
	err     error
}

func (f *fakeExpiredHandoffRescuer) RescueExpiredHandoff(_ context.Context, handoffID int64) (bool, error) {
	f.calls = append(f.calls, handoffID)
	return f.rescued, f.err
}

type rescueSweepRepo struct {
	*stubWorkerRepo
	active  []workerports.ActiveHandoff
	abandon []int64
}

func (r *rescueSweepRepo) ListActiveHandoffs(context.Context) ([]workerports.ActiveHandoff, error) {
	return r.active, nil
}

func (r *rescueSweepRepo) AbandonHandoff(_ context.Context, handoffID int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	r.abandon = append(r.abandon, handoffID)
	return true, nil
}

func rescueSweepService(t *testing.T, active []workerports.ActiveHandoff) (*Service, *rescueSweepRepo) {
	t.Helper()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &rescueSweepRepo{stubWorkerRepo: &stubWorkerRepo{}, active: active}
	s := repo.stores()
	s.HandoffSweep = repo
	svc := newTestService(stubTxManager{}, s, &recordingEventBus{}, nil, &stubClock{now: now}, logger, DefaultConfig())
	return svc, repo
}

func expiredNoteHandoff(id int64, triggerKind string) workerports.ActiveHandoff {
	due := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	return workerports.ActiveHandoff{
		ID: id, SessionID: 200 + id, AgentID: 11,
		State: domain.HandoffStateNote, DueAt: &due, TriggerKind: triggerKind,
	}
}

func TestSweepHandoffs_RescuesExpiredManualAndAutoNoteHandoffs(t *testing.T) {
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{
		expiredNoteHandoff(9, domain.HandoffTriggerManual),
		expiredNoteHandoff(10, domain.HandoffTriggerAuto),
	})
	rescuer := &fakeExpiredHandoffRescuer{rescued: true}
	svc.SetExpiredHandoffRescuer(rescuer)

	n, _, err := svc.sweepHandoffs(context.Background(), time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("sweepHandoffs: %v", err)
	}
	if n != 2 {
		t.Fatalf("sweep counted %d handoffs, want 2 rescued", n)
	}
	if len(rescuer.calls) != 2 || rescuer.calls[0] != 9 || rescuer.calls[1] != 10 {
		t.Fatalf("expected rescue attempts on handoffs 9 and 10, got %v", rescuer.calls)
	}
	if len(repo.abandon) != 0 {
		t.Fatalf("rescued handoffs must not be abandoned, got %v", repo.abandon)
	}
}

func TestSweepHandoffs_HibernateStillAbandoned(t *testing.T) {
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{
		expiredNoteHandoff(2, domain.HandoffTriggerHibernate),
	})
	rescuer := &fakeExpiredHandoffRescuer{rescued: true}
	svc.SetExpiredHandoffRescuer(rescuer)

	n, _, err := svc.sweepHandoffs(context.Background(), time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("sweepHandoffs: %v", err)
	}
	if n != 1 {
		t.Fatalf("sweep counted %d handoffs, want 1 abandoned", n)
	}
	if len(rescuer.calls) != 0 {
		t.Fatalf("hibernate handoffs must never reach the rescuer, got %v", rescuer.calls)
	}
	if len(repo.abandon) != 1 || repo.abandon[0] != 2 {
		t.Fatalf("expected handoff 2 abandoned, got %v", repo.abandon)
	}
}

func TestSweepHandoffs_RescueFailureFallsBackToAbandon(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	// A refused/failing rescuer abandons the expired auto handoff.
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(9, domain.HandoffTriggerAuto)})
	svc.SetExpiredHandoffRescuer(&fakeExpiredHandoffRescuer{err: errors.New("rescue refused")})
	n, _, err := svc.sweepHandoffs(context.Background(), now)
	if err != nil {
		t.Fatalf("sweepHandoffs with failing rescuer: %v", err)
	}
	if n != 1 || len(repo.abandon) != 1 || repo.abandon[0] != 9 {
		t.Fatalf("expected fallback abandon of handoff 9: n=%d abandon=%v", n, repo.abandon)
	}

	// A rescuer that declines (rescued=false, no error) lost a race with a
	// concurrent deposit: the handoff must be left alone, not abandoned.
	svc2, repo2 := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(8, domain.HandoffTriggerAuto)})
	svc2.SetExpiredHandoffRescuer(&fakeExpiredHandoffRescuer{})
	n, _, err = svc2.sweepHandoffs(context.Background(), now)
	if err != nil {
		t.Fatalf("sweepHandoffs with declining rescuer: %v", err)
	}
	if n != 0 || len(repo2.abandon) != 0 {
		t.Fatalf("declined rescue must not abandon: n=%d abandon=%v", n, repo2.abandon)
	}

	// No rescuer wired at all: abandon as before.
	svc3, repo3 := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(7, domain.HandoffTriggerAuto)})
	n, _, err = svc3.sweepHandoffs(context.Background(), now)
	if err != nil {
		t.Fatalf("sweepHandoffs without rescuer: %v", err)
	}
	if n != 1 || len(repo3.abandon) != 1 || repo3.abandon[0] != 7 {
		t.Fatalf("expected abandon of handoff 7: n=%d abandon=%v", n, repo3.abandon)
	}
}

// fakeReminderRescuer records the call order between the reminder sweep and
// the expired-manual rescue inside one worker sweep.
type fakeReminderRescuer struct {
	events []string
	sent   int
}

func (f *fakeReminderRescuer) RescueExpiredHandoff(_ context.Context, handoffID int64) (bool, error) {
	f.events = append(f.events, fmt.Sprintf("rescue:%d", handoffID))
	return true, nil
}

func (f *fakeReminderRescuer) SweepHandoffNoteReminders(_ context.Context) (int, error) {
	f.events = append(f.events, "sweep")
	return f.sent, nil
}

func TestSweepHandoffs_RemindsBeforeExpiryHandling(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(9, domain.HandoffTriggerManual)})
	rescuer := &fakeReminderRescuer{sent: 1}
	svc.SetExpiredHandoffRescuer(rescuer)
	svc.SetHandoffNoteReminderSweeper(rescuer)

	n, _, err := svc.sweepHandoffs(context.Background(), now)
	if err != nil {
		t.Fatalf("sweepHandoffs: %v", err)
	}
	if len(rescuer.events) != 2 || rescuer.events[0] != "sweep" || rescuer.events[1] != "rescue:9" {
		t.Fatalf("call order = %v, want reminder sweep before rescue", rescuer.events)
	}
	if n != 2 {
		t.Fatalf("sweep counted %d, want 1 reminder + 1 rescue", n)
	}
	if len(repo.abandon) != 0 {
		t.Fatalf("rescued handoff must not be abandoned, got %v", repo.abandon)
	}
}

func TestSweepHandoffs_UnreadRescueBoundedByAgeSinceDeadline(t *testing.T) {
	withinNow := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	svc, repo := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(9, domain.HandoffTriggerAuto)})
	svc.SetExpiredHandoffRescuer(&fakeExpiredHandoffRescuer{err: domain.ErrUnavailable})
	n, _, err := svc.sweepHandoffs(context.Background(), withinNow)
	if err != nil {
		t.Fatalf("sweepHandoffs within 1h: %v", err)
	}
	if n != 0 || len(repo.abandon) != 0 {
		t.Fatalf("expected handoff 9 kept within 1h: n=%d abandon=%v", n, repo.abandon)
	}

	pastNow := withinNow.Add(time.Second)
	svc2, repo2 := rescueSweepService(t, []workerports.ActiveHandoff{expiredNoteHandoff(9, domain.HandoffTriggerAuto)})
	svc2.SetExpiredHandoffRescuer(&fakeExpiredHandoffRescuer{err: domain.ErrUnavailable})
	n, _, err = svc2.sweepHandoffs(context.Background(), pastNow)
	if err != nil {
		t.Fatalf("sweepHandoffs past 1h: %v", err)
	}
	if n != 1 || len(repo2.abandon) != 1 || repo2.abandon[0] != 9 {
		t.Fatalf("expected abandon of handoff 9 past 1h: n=%d abandon=%v", n, repo2.abandon)
	}
}
