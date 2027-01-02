package worker

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

type movedCrews int

func (moved movedCrews) RunWaitingChanges(context.Context) (int, error) { return int(moved), nil }

func TestTheCrewChangesTickRunsWhatWaits(t *testing.T) {
	clk := &stubClock{now: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)}
	svc := newTestService(stubTxManager{}, (&stubWorkerRepo{}).stores(), &recordingEventBus{}, nil, clk, slog.New(slog.DiscardHandler), Config{})
	if count, err := svc.RunCrewChangesTick(context.Background()); count != 0 || err != nil {
		t.Errorf("without a runner: %d, %v", count, err)
	}
	svc.SetCrewChangeRunner(movedCrews(2))
	if count, err := svc.RunCrewChangesTick(context.Background()); count != 2 || err != nil {
		t.Errorf("tick: %d, %v", count, err)
	}
}
