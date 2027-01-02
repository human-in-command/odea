package handoff

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
	"odea/shared/apiv3"
)

type noticeBreadcrumb struct {
	agentID   int64
	sessionID int64
	kind      string
	line      string
	at        time.Time
}

type autoNoticeTestRepo struct {
	*autoQueueTestRepo
	mu               sync.Mutex
	notices          map[int64]domain.AutoHandoffNotice
	breadcrumbs      []noticeBreadcrumb
	notLaunchedByOda map[int64]bool
	endedHandoffs    map[int64]string
	pendingEndSince  map[int64]time.Time
	spawned          map[int64]domain.Action
	bus              *recordingEventBus
}

func (r *autoNoticeTestRepo) ClaimAutoHandoffNotice(_ context.Context, notice domain.AutoHandoffNotice) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.notices == nil {
		r.notices = make(map[int64]domain.AutoHandoffNotice)
	}
	if _, exists := r.notices[notice.SessionID]; exists {
		return false, nil
	}
	r.notices[notice.SessionID] = notice
	return true, nil
}

func (r *autoNoticeTestRepo) GetAutoHandoffNotice(_ context.Context, sessionID int64) (domain.AutoHandoffNotice, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.notices[sessionID]
	if !ok {
		return domain.AutoHandoffNotice{}, domain.ErrNotFound
	}
	return n, nil
}

func (r *autoNoticeTestRepo) ConsumeAutoHandoffNotice(_ context.Context, sessionID int64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.notices[sessionID]; !ok {
		return false, nil
	}
	delete(r.notices, sessionID)
	return true, nil
}

func (r *autoNoticeTestRepo) ClearAutoHandoffNotice(_ context.Context, sessionID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.notices, sessionID)
	return nil
}

func (r *autoNoticeTestRepo) ClearAutoHandoffNoticesBatch(_ context.Context, sessionIDs []int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sid := range sessionIDs {
		delete(r.notices, sid)
	}
	return nil
}

func (r *autoNoticeTestRepo) InsertSessionBreadcrumb(_ context.Context, toAgent int64, toSession *int64, kind, line string, now time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sid int64
	if toSession != nil {
		sid = *toSession
	}
	r.breadcrumbs = append(r.breadcrumbs, noticeBreadcrumb{
		agentID: toAgent, sessionID: sid, kind: kind, line: line, at: now,
	})
	return int64(len(r.breadcrumbs)), nil
}

func (r *autoNoticeTestRepo) GetSessionAutoHandoffGuard(ctx context.Context, sessionID int64) (domain.AutoHandoffGuard, error) {
	guard, err := r.autoQueueTestRepo.GetSessionAutoHandoffGuard(ctx, sessionID)
	if err != nil {
		return guard, err
	}
	r.mu.Lock()
	if r.notLaunchedByOda[sessionID] {
		guard.LaunchedByAgora = false
	}
	r.mu.Unlock()
	r.autoQueueTestRepo.mu.Lock()
	var lastAuto *time.Time
	for _, h := range r.handoffs {
		if h.TriggerKind == domain.HandoffTriggerAuto && h.OwnerUserID != nil && *h.OwnerUserID == guard.OwnerUserID {
			if h.State == domain.HandoffStateNote && h.DepositedAt != nil {
				continue
			}
			if lastAuto == nil || h.RequestedAt.After(*lastAuto) {
				ts := h.RequestedAt
				lastAuto = &ts
			}
		}
	}
	r.autoQueueTestRepo.mu.Unlock()
	guard.LastOwnerAutoAt = lastAuto
	return guard, nil
}

func (r *autoNoticeTestRepo) GetOwnerLastAutoHandoffAt(_ context.Context, ownerUserID int64) (*time.Time, error) {
	r.autoQueueTestRepo.mu.Lock()
	defer r.autoQueueTestRepo.mu.Unlock()
	var lastAuto *time.Time
	for _, h := range r.handoffs {
		if h.TriggerKind == domain.HandoffTriggerAuto && h.OwnerUserID != nil && *h.OwnerUserID == ownerUserID {
			if h.State == domain.HandoffStateNote && h.DepositedAt != nil {
				continue
			}
			if lastAuto == nil || h.RequestedAt.After(*lastAuto) {
				ts := h.RequestedAt
				lastAuto = &ts
			}
		}
	}
	return lastAuto, nil
}

func (r *autoNoticeTestRepo) DequeueAutoHandoffsBatch(_ context.Context, sessionIDs []int64) error {
	var toDrop []int64
	r.autoQueueTestRepo.mu.Lock()
	for _, sessionID := range sessionIDs {
		h, hasHandoff := r.handoffs[sessionID]
		if hasHandoff && h.State == domain.HandoffStateNote && h.DepositedAt != nil {
			continue
		}
		toDrop = append(toDrop, sessionID)
	}
	r.autoQueueTestRepo.mu.Unlock()
	return r.autoQueueTestRepo.DequeueAutoHandoffsBatch(context.Background(), toDrop)
}

func (r *autoNoticeTestRepo) UpdateHandoffNoteAndLaunch(_ context.Context, handoffID int64, note string, actionID int64, now time.Time) (domain.Handoff, error) {
	r.autoQueueTestRepo.mu.Lock()
	defer r.autoQueueTestRepo.mu.Unlock()
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			if h.TriggerKind == domain.HandoffTriggerAuto && h.DepositedAt != nil {
				h.RequestedAt = now
			}
			h.State = domain.HandoffStateLaunch
			h.HandoffNote = note
			h.ActionID = &actionID
			h.DepositedAt = &now
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *autoNoticeTestRepo) GetSessionLastSpawnAction(_ context.Context, sessionID int64) (*domain.Action, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if act, ok := r.spawned[sessionID]; ok {
		cp := act
		return &cp, nil
	}
	return nil, nil
}

func (r *autoNoticeTestRepo) SetHandoffPendingEnd(_ context.Context, handoffID int64, since time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pendingEndSince == nil {
		r.pendingEndSince = make(map[int64]time.Time)
	}
	r.pendingEndSince[handoffID] = since
	r.autoQueueTestRepo.mu.Lock()
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.WaitEndsAt = &since
			r.handoffs[sid] = h
		}
	}
	r.autoQueueTestRepo.mu.Unlock()
	return nil
}

func (r *autoNoticeTestRepo) GetPendingEndHandoffsBySessions(_ context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error) {
	r.autoQueueTestRepo.mu.Lock()
	defer r.autoQueueTestRepo.mu.Unlock()
	out := make(map[int64]domain.Handoff, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		h, ok := r.handoffs[sessionID]
		if ok && h.State == domain.HandoffStateDone && h.WaitEndsAt != nil && h.EndMode == "" {
			out[sessionID] = h
		}
	}
	return out, nil
}

func (r *autoNoticeTestRepo) TakePendingHandoffEnd(_ context.Context, handoffID int64) (bool, error) {
	r.autoQueueTestRepo.mu.Lock()
	defer r.autoQueueTestRepo.mu.Unlock()
	for sid, h := range r.handoffs {
		if h.ID == handoffID && h.State == domain.HandoffStateDone && h.WaitEndsAt != nil && h.EndMode == "" {
			h.WaitEndsAt = nil
			r.handoffs[sid] = h
			return true, nil
		}
	}
	return false, nil
}

func (r *autoNoticeTestRepo) SetHandoffEnd(_ context.Context, handoffID int64, endMode string, endActionID *int64) error {
	r.mu.Lock()
	if r.endedHandoffs == nil {
		r.endedHandoffs = make(map[int64]string)
	}
	r.endedHandoffs[handoffID] = endMode
	r.mu.Unlock()
	r.autoQueueTestRepo.mu.Lock()
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.EndMode = endMode
			h.EndActionID = endActionID
			h.WaitEndsAt = nil
			r.handoffs[sid] = h
		}
	}
	r.autoQueueTestRepo.mu.Unlock()
	return nil
}

func (r *autoNoticeTestRepo) ReadSuccession(context.Context, int64, int64) (domain.Succession, error) {
	return domain.Succession{}, nil
}

func (r *autoNoticeTestRepo) CompleteHandoffAttachment(
	_ context.Context,
	handoffID, _, _, successorSessionID int64,
	_ string,
	_ []byte,
	now time.Time,
) (bool, []domain.HandoffTransferredThread, error) {
	r.autoQueueTestRepo.mu.Lock()
	defer r.autoQueueTestRepo.mu.Unlock()
	for sid, h := range r.handoffs {
		if h.ID == handoffID && (h.State == domain.HandoffStateLaunch || h.State == domain.HandoffStateNote) {
			h.State = domain.HandoffStateDone
			h.SuccessorSessionID = &successorSessionID
			h.DoneAt = &now
			h.DueAt = nil
			r.handoffs[sid] = h
			return true, nil, nil
		}
	}
	return false, nil, nil
}

type autoNoticeHarness struct {
	ctx      context.Context
	clk      *stubClock
	eph      *autoQueueEphemeral
	sessRepo *lot1aSessionRepo
	repo     *autoNoticeTestRepo
	bus      *recordingEventBus
	svc      *Service
}

func newAutoNoticeHarness(t *testing.T, now time.Time) *autoNoticeHarness {
	t.Helper()
	base := newAutoQueueTestHarness(t, now)
	bus := &recordingEventBus{}
	repo := &autoNoticeTestRepo{
		autoQueueTestRepo: base.repo,
		notices:           make(map[int64]domain.AutoHandoffNotice),
		notLaunchedByOda:  make(map[int64]bool),
		spawned: map[int64]domain.Action{
			101: {ID: 5001, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateDone, Parameters: []byte(`{"tool":"claude-code"}`)},
			102: {ID: 5002, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateDone, Parameters: []byte(`{"tool":"claude-code"}`)},
			201: {ID: 5003, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateDone, Parameters: []byte(`{"tool":"claude-code"}`)},
		},
		bus: bus,
	}
	st := lot1aStores(repo.lot1aOrchRepo)
	st.ConnectorTelemetry = repo
	st.HandoffRelay = repo
	st.HandoffCore = repo
	st.Handoffs = repo
	st.HandoffReturns = repo
	st.HandoffInventory = repo
	st.AutoHandoffQueue = repo
	st.AutoHandoffNotices = repo
	st.HandoffReminders = nil
	st.Installations, st.ToolAccounts = repo, repo
	st.launches.Installations, st.launches.ToolAccounts = repo, repo
	st.accounts.Installations, st.accounts.InstallAccounts, st.accounts.ToolAccounts = repo, repo, repo
	st.launches.Handoffs, st.launches.AutoHandoffNotices = repo, repo
	svc := newTestService(stubTxManager{}, st, nil, base.sessRepo, bus, base.clk)
	svc.SetEphemeralStore(base.eph)
	return &autoNoticeHarness{
		ctx:      base.ctx,
		clk:      base.clk,
		eph:      base.eph,
		sessRepo: base.sessRepo,
		repo:     repo,
		bus:      bus,
		svc:      svc,
	}
}

func pushNoticeMetric(t *testing.T, h *autoNoticeHarness, ownerID, machineID, sessionID int64, used int, inTurn bool, nature, state string) runtimeapp.ConnectorSessionAck {
	t.Helper()
	ctxMax := 200000
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: ownerID, MachineID: machineID, MachineName: "devbox"}
	acks, err := runtimeBeside(h.svc, h.repo).PutConnectorSessionMetrics(h.ctx, actor, []runtimeapp.ConnectorSessionMetricInput{
		{
			SessionID:   sessionID,
			Tool:        "claude-code",
			ContextUsed: &used,
			ContextMax:  &ctxMax,
			InTurn:      &inTurn,
			Nature:      nature,
			MetricState: state,
		},
	})
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics(%d): %v", sessionID, err)
	}
	if len(acks) != 1 || !acks[0].Taken {
		t.Fatalf("unexpected acks for %d: %+v", sessionID, acks)
	}
	return acks[0]
}

func sessionActor(h *autoNoticeHarness, sessionID int64) domain.Actor {
	sess := h.sessRepo.sessions[sessionID]
	return domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      sess.OwnerUserID,
		AgentID:     sess.AgentID,
		SessionID:   sess.ID,
		MachineID:   sess.MachineID,
		MachineName: sess.MachineName,
	}
}

func TestInTurnNoticeDeliveredOnceWithoutCreatingHandoff(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC)
	h := newAutoNoticeHarness(t, now)

	ack := pushNoticeMetric(t, h, 1, 10, 101, 150000, true, "fill", "ok")
	if ack.AutoHandoffTriggered {
		t.Fatal("under threshold must not trigger auto handoff")
	}
	if len(h.repo.breadcrumbs) != 0 || len(h.repo.handoffs) != 0 {
		t.Fatalf("unexpected breadcrumbs/handoffs under threshold: %+v / %+v", h.repo.breadcrumbs, h.repo.handoffs)
	}

	h.clk.now = now.Add(10 * time.Second)
	ack = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
	if ack.AutoHandoffTriggered {
		t.Fatal("in-turn crossing under emergency cap must not trigger auto handoff")
	}
	if len(h.repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs = %d, want 1", len(h.repo.breadcrumbs))
	}
	bc := h.repo.breadcrumbs[0]
	if bc.sessionID != 101 || bc.kind != domain.BreadcrumbKindSignal || !strings.Contains(bc.line, "odea handoff-note") {
		t.Fatalf("unexpected notice breadcrumb: %+v", bc)
	}
	if len(h.repo.handoffs) != 0 {
		t.Fatalf("in-turn notice must never create a handoff row, got %+v", h.repo.handoffs)
	}
	var wokeDelivery bool
	for _, ev := range h.bus.events {
		if ev.Channel == shared.MachineDeliveryChannel(10) && ev.Type == string(domain.LiveTypeBreadcrumbCreated) {
			wokeDelivery = true
		}
	}
	if !wokeDelivery {
		t.Fatal("expected machine delivery channel wake on notice")
	}

	h.clk.now = now.Add(20 * time.Second)
	_ = pushNoticeMetric(t, h, 1, 10, 101, 175000, true, "fill", "ok")
	h.clk.now = now.Add(30 * time.Second)
	_ = pushNoticeMetric(t, h, 1, 10, 101, 180000, true, "fill", "ok")
	if len(h.repo.breadcrumbs) != 1 {
		t.Fatalf("expected still 1 notice breadcrumb, got %d", len(h.repo.breadcrumbs))
	}
	if len(h.repo.handoffs) != 0 {
		t.Fatalf("expected still 0 handoffs, got %+v", h.repo.handoffs)
	}
}

func TestInTurnNoticeRespectsEligibilityAndPostReturnCooldown(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 2, 10, 0, 0, time.UTC)

	t.Run("not launched by Odea gets no notice", func(t *testing.T) {
		t.Parallel()
		h := newAutoNoticeHarness(t, now)
		h.repo.notLaunchedByOda[101] = true
		_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 0 || len(h.repo.notices) != 0 {
			t.Fatalf("ineligible session must not receive notice: breadcrumbs=%d notices=%d", len(h.repo.breadcrumbs), len(h.repo.notices))
		}
	})

	t.Run("post-return cooldown blocks notice until 30m passes", func(t *testing.T) {
		t.Parallel()
		h := newAutoNoticeHarness(t, now)
		doneAt := now.Add(-10 * time.Minute)
		retAt := now.Add(-8 * time.Minute)
		h.repo.recentReturns = map[int64]domain.SuccessorRecentReturn{
			101: {DoneAt: &doneAt, ReturnedAt: &retAt},
		}
		_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 0 {
			t.Fatalf("post-return cooldown must block notice, got %d", len(h.repo.breadcrumbs))
		}

		h.clk.now = retAt.Add(30 * time.Minute)
		_ = pushNoticeMetric(t, h, 1, 10, 101, 172000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 1 {
			t.Fatalf("expected 1 notice after post-return cooldown expired, got %d", len(h.repo.breadcrumbs))
		}
	})
}

func TestUnauthorizedDepositRefusedWithNoHandoff(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 2, 20, 0, 0, time.UTC)
	h := newAutoNoticeHarness(t, now)

	_, _, err := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 101), 101, "My handoff note.")
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeNoHandoff {
		t.Fatalf("DepositHandoffNote without notice/handoff err = %v, want refusal %q", err, apiv3.CodeNoHandoff)
	}
}

func TestDepositWhileNoticeHoldsLaunchesAndEndsCleanly(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 2, 30, 0, 0, time.UTC)
	h := newAutoNoticeHarness(t, now)

	_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
	if len(h.repo.notices) != 1 {
		t.Fatalf("expected active notice, got %d", len(h.repo.notices))
	}

	h.clk.now = now.Add(15 * time.Second)
	handoff, act, err := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 101), 101, "## Next\nFinish tests.")
	if err != nil {
		t.Fatalf("DepositHandoffNote while notice holds: %v", err)
	}
	if handoff.State != domain.HandoffStateLaunch || handoff.TriggerKind != domain.HandoffTriggerAuto {
		t.Fatalf("unexpected handoff after deposit: %+v", handoff)
	}
	if act.ID == 0 || act.Type != domain.ActionTypeSessionSpawn {
		t.Fatalf("expected spawn action, got %+v", act)
	}
	if len(h.repo.notices) != 0 {
		t.Fatalf("notice must be consumed after deposit, got %+v", h.repo.notices)
	}

	_, _, err2 := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 101), 101, "Duplicate.")
	var ref *domain.Refusal
	if !errors.As(err2, &ref) || ref.Code != apiv3.CodeHandoffInProgress {
		t.Fatalf("duplicate deposit err = %v, want %q", err2, apiv3.CodeHandoffInProgress)
	}

	succ := domain.SessionDetail{Session: domain.Session{ID: 109, AgentID: 11, Code: "s109"}}
	done, _, _, attErr := h.svc.CompleteHandoffInAttachTx(h.ctx, act, succ, handoff.ID, h.clk.now)
	if attErr != nil || !done {
		t.Fatalf("CompleteHandoffInAttachTx = (%v, %v), want (true, nil)", done, attErr)
	}
	h.svc.AfterHandoffAttached(h.ctx, handoff.ID, succ, h.clk.now)
	if h.repo.endedHandoffs[handoff.ID] != "" {
		t.Fatalf("in-turn predecessor must wait for idle before terminating, got %q", h.repo.endedHandoffs[handoff.ID])
	}

	h.clk.now = h.clk.now.Add(10 * time.Second)
	_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, false, "fill", "ok")
	finished, fErr := h.svc.FinishHandoffsIfIdle(h.ctx, []int64{101})
	if fErr != nil || finished != 1 {
		t.Fatalf("FinishHandoffsIfIdle = (%d, %v), want (1, nil)", finished, fErr)
	}
	if h.repo.endedHandoffs[handoff.ID] != domain.HandoffEndTerminated {
		t.Fatalf("end_mode = %q, want %q", h.repo.endedHandoffs[handoff.ID], domain.HandoffEndTerminated)
	}
	lastAct := h.repo.createdActions[len(h.repo.createdActions)-1]
	if lastAct.Type != domain.ActionTypeSessionTerminate || !strings.Contains(string(lastAct.Parameters), string(apiv3.SessionEndHandoff)) {
		t.Fatalf("expected terminate action with handoff reason, got %+v (%s)", lastAct, string(lastAct.Parameters))
	}
}

func TestDepositWhileNoticeHoldsRespectsOwnerPaceQueue2344(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 2, 40, 0, 0, time.UTC)
	h := newAutoNoticeHarness(t, now)

	if ack := pushNoticeMetric(t, h, 1, 10, 101, 170000, false, "fill", "ok"); !ack.AutoHandoffTriggered {
		t.Fatal("session 101 must trigger at t=0")
	}

	h.clk.now = now.Add(10 * time.Second)
	_ = pushNoticeMetric(t, h, 1, 10, 102, 170000, true, "fill", "ok")
	if len(h.repo.notices) != 1 {
		t.Fatalf("expected notice for session 102, got %+v", h.repo.notices)
	}

	h.clk.now = now.Add(20 * time.Second)
	handoff102, act102, err := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 102), 102, "Session 102 note.")
	if err != nil {
		t.Fatalf("DepositHandoffNote(102) during pace wait: %v", err)
	}
	if handoff102.State != domain.HandoffStateNote || handoff102.DepositedAt == nil || act102.ID != 0 {
		t.Fatalf("expected queued handoff_note without immediate spawn, got handoff=%+v act=%+v", handoff102, act102)
	}

	h.clk.now = now.Add(25 * time.Second)
	_ = pushNoticeMetric(t, h, 1, 10, 102, 60000, true, "fill", "ok")

	_ = pushNoticeMetric(t, h, 2, 20, 201, 170000, true, "fill", "ok")
	if _, act201, err := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 201), 201, "Owner 2 note."); err != nil || act201.ID == 0 {
		t.Fatalf("owner 2 deposit must launch immediately, got act=%+v err=%v", act201, err)
	}

	h.clk.now = now.Add(45 * time.Second)
	if n, err := h.svc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 0 {
		t.Fatalf("DrainAutoHandoffQueue before pace = (%d, %v), want (0, nil)", n, err)
	}

	h.clk.now = now.Add(60 * time.Second)
	if n, err := h.svc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 1 {
		t.Fatalf("DrainAutoHandoffQueue at +60s = (%d, %v), want (1, nil)", n, err)
	}
	launched102 := h.repo.handoffs[102]
	if launched102.State != domain.HandoffStateLaunch || launched102.ActionID == nil || *launched102.ActionID == 0 {
		t.Fatalf("session 102 must transition to launch at +60s, got %+v", launched102)
	}
	if !slices.Equal(h.repo.launched, []int64{101, 102, 201}) {
		t.Fatalf("auto handoff launch order = %v, want [101 102 201]", h.repo.launched)
	}

	h.clk.now = now.Add(75 * time.Second)
	if ack := pushNoticeMetric(t, h, 1, 10, 103, 170000, false, "fill", "ok"); ack.AutoHandoffTriggered {
		t.Fatal("session 103 at +75s must wait for pace after 102 launched at +60s")
	}
}

func TestClearOnCompactionRearmsAndPauseAsksOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)

	t.Run("compaction clears notice so late deposit fails, then re-crossing re-arms", func(t *testing.T) {
		t.Parallel()
		h := newAutoNoticeHarness(t, now)

		_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 1 || len(h.repo.notices) != 1 {
			t.Fatalf("expected initial notice, got breadcrumbs=%d notices=%d", len(h.repo.breadcrumbs), len(h.repo.notices))
		}

		h.clk.now = now.Add(5 * time.Second)
		_ = pushNoticeMetric(t, h, 1, 10, 101, 1000, true, "cumulative", "ok")
		_ = pushNoticeMetric(t, h, 1, 10, 101, 0, true, "fill", "failed")
		if len(h.repo.notices) != 1 {
			t.Fatal("transient invalid metric must not clear notice")
		}

		h.clk.now = now.Add(15 * time.Second)
		_ = pushNoticeMetric(t, h, 1, 10, 101, 70000, true, "fill", "ok")
		if len(h.repo.notices) != 0 {
			t.Fatalf("expected notice cleared after compaction, got %+v", h.repo.notices)
		}

		_, _, err := h.svc.DepositHandoffNote(h.ctx, sessionActor(h, 101), 101, "Late note after compaction.")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNoHandoff {
			t.Fatalf("late deposit err = %v, want %q", err, apiv3.CodeNoHandoff)
		}
		if len(h.repo.handoffs) != 0 || len(h.repo.createdActions) != 0 {
			t.Fatalf("late deposit must launch nothing, got handoffs=%+v actions=%+v", h.repo.handoffs, h.repo.createdActions)
		}

		h.clk.now = now.Add(30 * time.Second)
		_ = pushNoticeMetric(t, h, 1, 10, 101, 165000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 2 || len(h.repo.notices) != 1 {
			t.Fatalf("expected re-armed notice #2, got breadcrumbs=%d notices=%d", len(h.repo.breadcrumbs), len(h.repo.notices))
		}
	})

	t.Run("pausing above threshold after notice asks normal handoff once", func(t *testing.T) {
		t.Parallel()
		h := newAutoNoticeHarness(t, now)

		_ = pushNoticeMetric(t, h, 1, 10, 101, 170000, true, "fill", "ok")
		if len(h.repo.breadcrumbs) != 1 || len(h.repo.handoffs) != 0 {
			t.Fatalf("expected 1 notice and 0 handoffs, got breadcrumbs=%d handoffs=%d", len(h.repo.breadcrumbs), len(h.repo.handoffs))
		}

		h.clk.now = now.Add(20 * time.Second)
		ack := pushNoticeMetric(t, h, 1, 10, 101, 170000, false, "fill", "ok")
		if !ack.AutoHandoffTriggered {
			t.Fatal("pausing above threshold after notice must trigger normal auto handoff")
		}
		if len(h.repo.notices) != 0 {
			t.Fatalf("notice must be cleared when normal handoff is requested, got %+v", h.repo.notices)
		}
		if len(h.repo.launched) != 1 || h.repo.launched[0] != 101 {
			t.Fatalf("expected exactly one auto handoff for 101, got %v", h.repo.launched)
		}

		h.clk.now = now.Add(40 * time.Second)
		if ack2 := pushNoticeMetric(t, h, 1, 10, 101, 175000, false, "fill", "ok"); ack2.AutoHandoffTriggered {
			t.Fatal("must never ask a second handoff")
		}
		h.clk.now = now.Add(50 * time.Second)
		_ = pushNoticeMetric(t, h, 1, 10, 101, 176000, true, "fill", "ok")
		if len(h.repo.launched) != 1 || len(h.repo.breadcrumbs) != 2 {
			t.Fatalf("expected 1 handoff and 2 breadcrumbs (notice + request), got launched=%v breadcrumbs=%d",
				h.repo.launched, len(h.repo.breadcrumbs))
		}
	})
}

var _ handoffports.AutoHandoffNoticeRepository = (*autoNoticeTestRepo)(nil)
