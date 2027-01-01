package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type failingWakeupRepo struct {
	stubWorkerRepo
	fired []int64
}

func (*failingWakeupRepo) ClaimDueWakeups(context.Context, time.Time, int) ([]workerports.WakeupRow, error) {
	return []workerports.WakeupRow{
		{ID: 1, ThreadID: 11, Number: 1, ThreadState: domain.ThreadStateOpen, Body: "first"},
		{ID: 2, ThreadID: 22, Number: 1, ThreadState: domain.ThreadStateOpen, Body: "second"},
	}, nil
}

func (*failingWakeupRepo) CountWakeupRecipients(context.Context, int64) (int, error) { return 1, nil }

func (r *failingWakeupRepo) MarkWakeupFired(_ context.Context, id, _ int64, _ int, _ *time.Time, _, _ string, _ time.Time) error {
	if id == 1 {
		return errors.New("cannot mark first wake-up")
	}
	r.fired = append(r.fired, id)
	return nil
}

func (*failingWakeupRepo) StopWakeup(context.Context, int64, string, string, time.Time) (bool, error) {
	return false, errors.New("unexpected stop")
}

type wakeupTx struct {
	stubTxManager
	repo *failingWakeupRepo
}

func (tx wakeupTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	before := len(tx.repo.sysMessages)
	err := fn(ctx)
	if err != nil {
		tx.repo.sysMessages = tx.repo.sysMessages[:before]
	}
	return err
}

func TestDueWakeupFailureIsolated(t *testing.T) {
	repo := &failingWakeupRepo{}
	s := &Service{
		tx:     wakeupTx{repo: repo},
		stores: Stores{Wakeups: repo, ThreadOutputs: repo},
		logger: slog.Default(),
		cfg:    Config{Location: time.UTC, WakeupBatchLimit: 2},
	}
	total, ids, events, err := s.processDueWakeups(t.Context(), time.Unix(1000, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.sysMessages) != 1 || len(repo.fired) != 1 || repo.fired[0] != 2 {
		t.Fatalf("messages=%v fired=%v", repo.sysMessages, repo.fired)
	}
	if total != 1 || len(ids) != 1 || ids[0] != 22 || len(events) != 1 || events[0].ThreadID != 22 {
		t.Fatalf("total=%d ids=%v events=%v", total, ids, events)
	}
}
