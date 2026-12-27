package worker

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type causeRecordingSweep struct {
	*stubWorkerRepo
	active  []workerports.ActiveHandoff
	written []domain.HandoffAbandonCause
}

func (c *causeRecordingSweep) ListActiveHandoffs(_ context.Context) ([]workerports.ActiveHandoff, error) {
	return c.active, nil
}

func (c *causeRecordingSweep) AbandonHandoff(_ context.Context, _ int64, cause domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	c.written = append(c.written, cause)
	return true, nil
}

func (c *causeRecordingSweep) SilentlyCancelHandoff(_ context.Context, _ int64, cause domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	c.written = append(c.written, cause)
	return true, nil
}

func TestSweeperAbandonWritesTheCauseOfEachPlace(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	past := now.Add(-10 * time.Minute)
	future := now.Add(time.Hour)
	launchDetail := []byte(`{"status":"rejected","detail":"folder missing"}`)
	cases := []struct {
		name string
		h    workerports.ActiveHandoff
		want domain.HandoffAbandonCause
	}{
		{
			name: "session ended before its note",
			h:    workerports.ActiveHandoff{ID: 1, State: domain.HandoffStateNote, SessionEnded: true, DueAt: &future},
			want: domain.HandoffAbandonSessionEnded,
		},
		{
			name: "note deadline with no rescuer",
			h:    workerports.ActiveHandoff{ID: 2, State: domain.HandoffStateNote, DueAt: &past, TriggerKind: domain.HandoffTriggerManual},
			want: domain.HandoffAbandonNoteExpired,
		},
		{
			name: "successor declaration deadline",
			h:    workerports.ActiveHandoff{ID: 3, State: domain.HandoffStateLaunch, DueAt: &past, TriggerKind: domain.HandoffTriggerManual},
			want: domain.HandoffAbandonSuccessorNotDeclared,
		},
		{
			name: "launch rejected by the connector",
			h:    workerports.ActiveHandoff{ID: 4, State: domain.HandoffStateLaunch, DueAt: &future, ActionState: domain.ActionStateRejected, ActionResult: launchDetail},
			want: domain.HandoffAbandonLaunchRefused,
		},
		{
			name: "launch failed",
			h:    workerports.ActiveHandoff{ID: 5, State: domain.HandoffStateLaunch, DueAt: &future, ActionState: domain.ActionStateFailed},
			want: domain.HandoffAbandonLaunchFailed,
		},
		{
			name: "launch cancelled",
			h:    workerports.ActiveHandoff{ID: 6, State: domain.HandoffStateLaunch, DueAt: &future, ActionState: domain.ActionStateCancelled},
			want: domain.HandoffAbandonLaunchFailed,
		},
		{
			name: "launch completed without declaring a session",
			h:    workerports.ActiveHandoff{ID: 7, State: domain.HandoffStateLaunch, DueAt: &future, ActionState: domain.ActionStateDone, ActionResult: []byte(`{}`)},
			want: domain.HandoffAbandonSuccessorNotDeclared,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &causeRecordingSweep{stubWorkerRepo: &stubWorkerRepo{}, active: []workerports.ActiveHandoff{tc.h}}
			svc := newTestService(stubTxManager{}, Stores{
				HandoffSweep:  rec,
				ThreadOutputs: rec,
			}, nil, nil, &stubClock{now: now}, nil, Config{})
			if _, err := svc.abandonOverdueActiveHandoffs(context.Background(), now); err != nil {
				t.Fatalf("abandonOverdueActiveHandoffs: %v", err)
			}
			if len(rec.written) != 1 || rec.written[0] != tc.want {
				t.Fatalf("written causes = %v, want [%s]", rec.written, tc.want)
			}
		})
	}
}
