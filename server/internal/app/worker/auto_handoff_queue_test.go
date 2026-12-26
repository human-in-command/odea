package worker

import (
	"context"
	"errors"
	"testing"

	workerports "odea/server/internal/ports/worker"
)

type stubAutoHandoffDrainer struct {
	calls int
	n     int
	err   error
}

func (d *stubAutoHandoffDrainer) DrainAutoHandoffQueue(context.Context) (int, error) {
	d.calls++
	return d.n, d.err
}

func TestRunAutoHandoffQueueTick(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	svcNoDrainer := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: true}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	if n, err := svcNoDrainer.RunAutoHandoffQueueTick(ctx); err != nil || n != 0 {
		t.Fatalf("nil drainer = (%d, %v), want (0, nil)", n, err)
	}

	drainer := &stubAutoHandoffDrainer{n: 2}
	svcLockedOut := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: false}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	svcLockedOut.SetAutoHandoffQueueDrainer(drainer)
	if n, err := svcLockedOut.RunAutoHandoffQueueTick(ctx); err != nil || n != 0 || drainer.calls != 0 {
		t.Fatalf("unacquired lock = (%d, %v, calls=%d), want (0, nil, 0)", n, err, drainer.calls)
	}

	svc := newTestService(nil, Stores{Locks: &lockStubWorkerRepo{acquired: true}}, nil, nil, nil, nil, Config{DisableSweeper: true})
	svc.SetAutoHandoffQueueDrainer(drainer)
	if n, err := svc.RunAutoHandoffQueueTick(ctx); err != nil || n != 2 || drainer.calls != 1 {
		t.Fatalf("acquired lock = (%d, %v, calls=%d), want (2, nil, 1)", n, err, drainer.calls)
	}

	drainer.err = errors.New("boom")
	if _, err := svc.RunAutoHandoffQueueTick(ctx); err == nil {
		t.Fatal("expected drainer error to propagate")
	}
	_ = workerports.TickMetrics(nil)
}
