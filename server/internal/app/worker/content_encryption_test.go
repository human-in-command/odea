package worker

import (
	"context"
	"errors"
	"testing"
)

type stubContentEncryptionRunner struct {
	calls   int
	changed int
	err     error
}

func (r *stubContentEncryptionRunner) RunNextBatch(context.Context) (int, error) {
	r.calls++
	return r.changed, r.err
}

func TestRunContentEncryptionTick(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	svcNoRunner := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: true}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	if changed, err := svcNoRunner.RunContentEncryptionTick(ctx); err != nil || changed != 0 {
		t.Fatalf("nil runner = (%d, %v), want (0, nil)", changed, err)
	}

	runner := &stubContentEncryptionRunner{changed: 4}
	svcLockedOut := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: false}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	svcLockedOut.SetContentEncryptionRunner(runner)
	if changed, err := svcLockedOut.RunContentEncryptionTick(ctx); err != nil || changed != 0 || runner.calls != 0 {
		t.Fatalf("unacquired lock = (%d, %v, calls=%d), want (0, nil, 0)", changed, err, runner.calls)
	}

	svc := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: true}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	svc.SetContentEncryptionRunner(runner)
	if changed, err := svc.RunContentEncryptionTick(ctx); err != nil || changed != 4 || runner.calls != 1 {
		t.Fatalf("acquired lock = (%d, %v, calls=%d), want (4, nil, 1)", changed, err, runner.calls)
	}

	runner.err = errors.New("reencrypt tick failed")
	if _, err := svc.RunContentEncryptionTick(ctx); err == nil {
		t.Fatal("expected runner error to propagate")
	}
}
