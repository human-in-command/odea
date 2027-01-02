package handoff

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

type o1HandoffBatchStub struct {
	handoffports.AutoHandoffQueueRepository
	handoffports.AutoHandoffNoticeRepository
	handoffports.HandoffRelayRepository
	handoffports.HandoffReturnRepository
	handoffports.HandoffLifecycleRepository
	handoffports.HandoffReminderRepository
	handoffports.DeliveryRepository

	dequeueBatchCalls [][]int64
	clearNoticeBatch  [][]int64
	clearNoticeSingle []int64

	pendingBatchCalls int
	pendingBySession  map[int64]domain.Handoff
	activeBatchCalls  int
	activeBySession   map[int64]domain.Handoff

	claimedPending  []int64
	endedHandoffs   []int64
	claimedReminder []int64
	deliveryErrFor  map[int64]error
}

func (r *o1HandoffBatchStub) DequeueAutoHandoffsBatch(_ context.Context, ids []int64) error {
	r.dequeueBatchCalls = append(r.dequeueBatchCalls, append([]int64(nil), ids...))
	return nil
}

func (r *o1HandoffBatchStub) ClearAutoHandoffNotice(_ context.Context, id int64) error {
	r.clearNoticeSingle = append(r.clearNoticeSingle, id)
	return nil
}

func (r *o1HandoffBatchStub) ClearAutoHandoffNoticesBatch(_ context.Context, ids []int64) error {
	r.clearNoticeBatch = append(r.clearNoticeBatch, append([]int64(nil), ids...))
	return nil
}

func (r *o1HandoffBatchStub) GetPendingEndHandoffsBySessions(_ context.Context, ids []int64) (map[int64]domain.Handoff, error) {
	r.pendingBatchCalls++
	out := make(map[int64]domain.Handoff)
	for _, id := range ids {
		if h, ok := r.pendingBySession[id]; ok {
			out[id] = h
		}
	}
	return out, nil
}

func (r *o1HandoffBatchStub) TakePendingHandoffEnd(_ context.Context, handoffID int64) (bool, error) {
	r.claimedPending = append(r.claimedPending, handoffID)
	return true, nil
}

func (r *o1HandoffBatchStub) SetHandoffEnd(_ context.Context, handoffID int64, _ string, _ *int64) error {
	r.endedHandoffs = append(r.endedHandoffs, handoffID)
	return nil
}

func (r *o1HandoffBatchStub) GetActiveHandoffsBySessions(_ context.Context, ids []int64) (map[int64]domain.Handoff, error) {
	r.activeBatchCalls++
	out := make(map[int64]domain.Handoff)
	for _, id := range ids {
		if h, ok := r.activeBySession[id]; ok {
			out[id] = h
		}
	}
	return out, nil
}

func (r *o1HandoffBatchStub) GetDeliverySessionState(_ context.Context, sessionID int64) (domain.DeliverySessionState, error) {
	if err := r.deliveryErrFor[sessionID]; err != nil {
		return domain.DeliverySessionState{}, err
	}
	return domain.DeliverySessionState{
		SessionID: sessionID,
		MachineID: 5,
		Deliverer: "connector",
	}, nil
}

func (r *o1HandoffBatchStub) ClaimHandoffNoteReminder(_ context.Context, handoffID int64, _, _ time.Time) (domain.Handoff, bool, error) {
	r.claimedReminder = append(r.claimedReminder, handoffID)
	for _, h := range r.activeBySession {
		if h.ID == handoffID {
			return h, true, nil
		}
	}
	return domain.Handoff{ID: handoffID}, true, nil
}

func (r *o1HandoffBatchStub) InsertSessionBreadcrumb(context.Context, int64, *int64, string, string, time.Time) (int64, error) {
	return 1, nil
}

type o1SessionLookupStub struct {
	errFor map[int64]error
}

func (s *o1SessionLookupStub) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if err := s.errFor[id]; err != nil {
		return domain.SessionDetail{}, err
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func TestMaybeTriggerAutoHandoffsO1AndDuplicateFallback(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 5}
	cfg := domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 100000}

	run := func(ids []int64) *o1HandoffBatchStub {
		repo := &o1HandoffBatchStub{}
		svc := &Service{
			stores: Stores{
				AutoHandoffQueue:   repo,
				AutoHandoffNotices: repo,
				HandoffRelay:       repo,
			},
			sessions: &o1SessionLookupStub{},
			clock:    &stubClock{now: now},
		}
		items := make([]runtimeapp.AutoHandoffMetricItem, len(ids))
		used, max := 20000, 200000
		inTurn := false
		for i, id := range ids {
			items[i] = runtimeapp.AutoHandoffMetricItem{
				Input:  runtimeapp.ConnectorSessionMetricInput{SessionID: id, ContextUsed: &used, ContextMax: &max, InTurn: &inTurn},
				Nature: "fill",
				State:  "ok",
			}
		}
		got := svc.MaybeTriggerAutoHandoffs(context.Background(), actor, items, cfg, now)
		if len(got) != len(ids) {
			t.Fatalf("triggered len = %d, want %d", len(got), len(ids))
		}
		return repo
	}

	r1 := run([]int64{42})
	r15 := run([]int64{15, 3, 12, 1, 8, 14, 6, 2, 11, 5, 9, 4, 13, 7, 10})
	if len(r1.dequeueBatchCalls) != 1 || len(r15.dequeueBatchCalls) != 1 {
		t.Fatalf("dequeue calls: N=1=%d N=15=%d, want 1 each", len(r1.dequeueBatchCalls), len(r15.dequeueBatchCalls))
	}
	if len(r1.clearNoticeBatch) != 1 || len(r15.clearNoticeBatch) != 1 {
		t.Fatalf("clear notice calls: N=1=%d N=15=%d, want 1 each", len(r1.clearNoticeBatch), len(r15.clearNoticeBatch))
	}
	wantSorted := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if !reflect.DeepEqual(r15.dequeueBatchCalls[0], wantSorted) {
		t.Fatalf("dequeue ids = %v, want sorted %v", r15.dequeueBatchCalls[0], wantSorted)
	}
	if !reflect.DeepEqual(r15.clearNoticeBatch[0], wantSorted) {
		t.Fatalf("clear notice ids = %v, want sorted %v", r15.clearNoticeBatch[0], wantSorted)
	}

	rDup := run([]int64{10, 10})
	if len(rDup.dequeueBatchCalls) != 2 || len(rDup.clearNoticeSingle) != 2 {
		t.Fatalf("duplicate fallback expected 2 sequential calls each, got dequeue=%d clear=%d", len(rDup.dequeueBatchCalls), len(rDup.clearNoticeSingle))
	}
}

func TestFinishHandoffsIfIdleAndNoteRemindersO1AndErrorIsolation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	ackedAt := now.Add(-2 * time.Minute)
	dueAt := now.Add(5 * time.Minute)
	waitSince := now.Add(-time.Minute)

	ids15 := make([]int64, 15)
	for i := range ids15 {
		ids15[i] = int64(100 + i)
	}

	repoEmpty := &o1HandoffBatchStub{}
	svcEmpty := &Service{
		stores: Stores{
			HandoffReturns:   repoEmpty,
			HandoffReminders: repoEmpty,
		},
		sessions: &o1SessionLookupStub{},
		clock:    &stubClock{now: now},
	}
	if n, err := svcEmpty.FinishHandoffsIfIdle(context.Background(), ids15[:1]); err != nil || n != 0 {
		t.Fatalf("FinishHandoffsIfIdle(1) = (%d, %v)", n, err)
	}
	if n, err := svcEmpty.FinishHandoffsIfIdle(context.Background(), ids15); err != nil || n != 0 {
		t.Fatalf("FinishHandoffsIfIdle(15) = (%d, %v)", n, err)
	}
	if repoEmpty.pendingBatchCalls != 2 {
		t.Fatalf("pendingBatchCalls = %d, want 2 (1 per batch)", repoEmpty.pendingBatchCalls)
	}
	if n, err := svcEmpty.MaybeSendHandoffNoteReminders(context.Background(), ids15[:1]); err != nil || n != 0 {
		t.Fatalf("MaybeSendHandoffNoteReminders(1) = (%d, %v)", n, err)
	}
	if n, err := svcEmpty.MaybeSendHandoffNoteReminders(context.Background(), ids15); err != nil || n != 0 {
		t.Fatalf("MaybeSendHandoffNoteReminders(15) = (%d, %v)", n, err)
	}
	if repoEmpty.activeBatchCalls != 2 {
		t.Fatalf("activeBatchCalls = %d, want 2 (1 per batch)", repoEmpty.activeBatchCalls)
	}

	errSession10 := errors.New("session 10 read failed")
	repoIso := &o1HandoffBatchStub{
		pendingBySession: map[int64]domain.Handoff{
			10: {ID: 1, SessionID: 10, State: domain.HandoffStateDone, WaitEndsAt: &waitSince},
			20: {ID: 2, SessionID: 20, State: domain.HandoffStateDone, WaitEndsAt: &waitSince},
		},
		activeBySession: map[int64]domain.Handoff{
			10: {ID: 11, SessionID: 10, AgentID: 1, State: domain.HandoffStateNote, NoteSignalAckedAt: &ackedAt, DueAt: &dueAt},
			20: {ID: 12, SessionID: 20, AgentID: 2, State: domain.HandoffStateNote, NoteSignalAckedAt: &ackedAt, DueAt: &dueAt},
		},
		deliveryErrFor: map[int64]error{10: errSession10},
	}
	svcIso := &Service{
		tx: stubTxManager{},
		stores: Stores{
			HandoffReturns:   repoIso,
			Handoffs:         repoIso,
			HandoffReminders: repoIso,
			HandoffRelay:     repoIso,
			Delivery:         repoIso,
		},
		sessions: &o1SessionLookupStub{errFor: map[int64]error{10: errSession10}},
		clock:    &stubClock{now: now},
	}
	svcIso.SetEphemeralStore(&autoQueueEphemeral{presences: map[int64]ports.SessionPresence{}})

	finished, fErr := svcIso.FinishHandoffsIfIdle(context.Background(), []int64{10, 20})
	if finished != 1 || !errors.Is(fErr, errSession10) {
		t.Fatalf("FinishHandoffsIfIdle isolation = (%d, %v), want (1, errSession10)", finished, fErr)
	}
	if !reflect.DeepEqual(repoIso.endedHandoffs, []int64{2}) {
		t.Fatalf("ended handoffs = %v, want [2]", repoIso.endedHandoffs)
	}

	sent, rErr := svcIso.MaybeSendHandoffNoteReminders(context.Background(), []int64{10, 20})
	if sent != 1 || !errors.Is(rErr, errSession10) {
		t.Fatalf("MaybeSendHandoffNoteReminders isolation = (%d, %v), want (1, errSession10)", sent, rErr)
	}
	if !reflect.DeepEqual(repoIso.claimedReminder, []int64{12}) {
		t.Fatalf("claimed reminders = %v, want [12]", repoIso.claimedReminder)
	}
}
