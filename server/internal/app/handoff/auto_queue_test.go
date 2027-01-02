package handoff

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
)

type autoQueueEphemeral struct {
	mu        sync.Mutex
	kv        map[string][]byte
	presences map[int64]ports.SessionPresence
}

func newAutoQueueEphemeral() *autoQueueEphemeral {
	return &autoQueueEphemeral{
		kv:        make(map[string][]byte),
		presences: make(map[int64]ports.SessionPresence),
	}
}

func (e *autoQueueEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.kv[key] = slices.Clone(value)
	return nil
}

func (e *autoQueueEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	v, ok := e.kv[key]
	if !ok {
		return nil, false, nil
	}
	return slices.Clone(v), true, nil
}

func (e *autoQueueEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	v, ok := e.kv[key]
	if !ok {
		return nil, false, nil
	}
	delete(e.kv, key)
	return slices.Clone(v), true, nil
}

func (e *autoQueueEphemeral) UpsertPresence(_ context.Context, p ports.SessionPresence, _ time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.presences[p.SessionID] = p
	return nil
}

func (e *autoQueueEphemeral) UpsertPresencesBatch(ctx context.Context, presences []ports.SessionPresence, ttl time.Duration) error {
	for _, p := range presences {
		if err := e.UpsertPresence(ctx, p, ttl); err != nil {
			return err
		}
	}
	return nil
}

func (e *autoQueueEphemeral) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.presences[sessionID]
	if !ok {
		return nil, nil
	}
	cp := p
	return &cp, nil
}

func (e *autoQueueEphemeral) GetPresences(_ context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[int64]ports.SessionPresence, len(sessionIDs))
	for _, id := range sessionIDs {
		if p, ok := e.presences[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (e *autoQueueEphemeral) DeletePresence(_ context.Context, sessionID int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.presences, sessionID)
	return nil
}

type autoQueueTestRepo struct {
	*hibernateWakeTestRepo
	sessions *lot1aSessionRepo
	mu       sync.Mutex
	autoCfgs map[int64]domain.UserAutoSuccessorConfig
	measures map[int64]domain.SessionMeasure
	queue    []domain.AutoHandoffQueueEntry
	nextSeq  int64
	launched []int64
	replaced map[int64]bool
}

func (r *autoQueueTestRepo) GetUserAutoSuccessorConfig(_ context.Context, userID int64) (domain.UserAutoSuccessorConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cfg, ok := r.autoCfgs[userID]; ok {
		return cfg, nil
	}
	return r.autoCfg, nil
}

func (r *autoQueueTestRepo) GetConnectorSessionGuards(_ context.Context, sessionIDs []int64) (map[int64]runtimeports.ConnectorSessionGuard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[int64]runtimeports.ConnectorSessionGuard, len(sessionIDs))
	for _, id := range sessionIDs {
		sess, ok := r.sessions.sessions[id]
		if !ok {
			continue
		}
		var used *int
		if m, mok := r.measures[id]; mok {
			used = m.ContextUsed
		}
		out[id] = runtimeports.ConnectorSessionGuard{
			SessionID:   id,
			MachineID:   sess.MachineID,
			Ended:       sess.EndedAt != nil,
			ContextUsed: used,
			Model:       "claude-opus-5-5",
			Reasoning:   "high",
			Adapter:     sess.Adapter,
			AgentType:   sess.AgentType,
		}
	}
	return out, nil
}

func (r *autoQueueTestRepo) UpsertSessionMetrics(_ context.Context, rec domain.SessionMetricRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.measures == nil {
		r.measures = make(map[int64]domain.SessionMeasure)
	}
	m := r.measures[rec.SessionID]
	m.SessionID = rec.SessionID
	if rec.ContextUsed != nil {
		v := *rec.ContextUsed
		m.ContextUsed = &v
	}
	if rec.ContextMax != nil {
		v := *rec.ContextMax
		m.ContextMax = &v
	}
	if rec.Nature != "" {
		v := rec.Nature
		m.Nature = &v
	}
	if rec.MetricState != "" {
		v := rec.MetricState
		m.State = &v
	}
	r.measures[rec.SessionID] = m
	return nil
}

func (r *autoQueueTestRepo) UpsertSessionMetricsBatch(ctx context.Context, recs []domain.SessionMetricRecord) error {
	for _, rec := range recs {
		if err := r.UpsertSessionMetrics(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *autoQueueTestRepo) ListSessionMeasures(_ context.Context, sessionIDs []int64) ([]domain.SessionMeasure, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.SessionMeasure, 0, len(sessionIDs))
	for _, id := range sessionIDs {
		if m, ok := r.measures[id]; ok {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *autoQueueTestRepo) GetSessionAutoHandoffGuard(_ context.Context, sessionID int64) (domain.AutoHandoffGuard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions.sessions[sessionID]
	if !ok {
		return domain.AutoHandoffGuard{}, domain.ErrNotFound
	}
	guard := domain.AutoHandoffGuard{
		SessionEnded:    sess.EndedAt != nil,
		LaunchedByAgora: true,
		OwnerUserID:     sess.OwnerUserID,
		Replaced:        r.replaced[sessionID],
	}
	if h, ok := r.handoffs[sessionID]; ok {
		if h.State == domain.HandoffStateNote || h.State == domain.HandoffStateLaunch {
			guard.HasActiveHandoff = true
		}
		if h.State == domain.HandoffStateDone {
			guard.AlreadyRelayed = true
		}
	}
	var lastAuto *time.Time
	for _, h := range r.handoffs {
		if h.TriggerKind == domain.HandoffTriggerAuto && h.OwnerUserID != nil && *h.OwnerUserID == sess.OwnerUserID {
			if lastAuto == nil || h.RequestedAt.After(*lastAuto) {
				ts := h.RequestedAt
				lastAuto = &ts
			}
		}
	}
	guard.LastOwnerAutoAt = lastAuto
	return guard, nil
}

func (r *autoQueueTestRepo) CreateHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out, err := r.hibernateWakeTestRepo.CreateHandoff(ctx, h)
	if err == nil && h.TriggerKind == domain.HandoffTriggerAuto {
		r.launched = append(r.launched, h.SessionID)
	}
	return out, err
}

func (r *autoQueueTestRepo) EnqueueAutoHandoff(_ context.Context, sessionID, ownerUserID int64, queuedAt time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.queue {
		if e.SessionID == sessionID {
			return false, nil
		}
	}
	r.nextSeq++
	r.queue = append(r.queue, domain.AutoHandoffQueueEntry{
		SessionID:   sessionID,
		OwnerUserID: ownerUserID,
		QueuedAt:    queuedAt,
		Seq:         r.nextSeq,
	})
	return true, nil
}

func (r *autoQueueTestRepo) KeepHandoffNote(context.Context, int64, string, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *autoQueueTestRepo) DequeueAutoHandoffsBatch(_ context.Context, sessionIDs []int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	drop := make(map[int64]bool, len(sessionIDs))
	for _, id := range sessionIDs {
		drop[id] = true
	}
	filtered := r.queue[:0]
	for _, e := range r.queue {
		if !drop[e.SessionID] {
			filtered = append(filtered, e)
		}
	}
	r.queue = filtered
	return nil
}

func (r *autoQueueTestRepo) ListAutoHandoffQueue(_ context.Context) ([]domain.AutoHandoffQueueEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := slices.Clone(r.queue)
	slices.SortFunc(out, func(a, b domain.AutoHandoffQueueEntry) int {
		if a.OwnerUserID != b.OwnerUserID {
			if a.OwnerUserID < b.OwnerUserID {
				return -1
			}
			return 1
		}
		if c := a.QueuedAt.Compare(b.QueuedAt); c != 0 {
			return c
		}
		if a.Seq < b.Seq {
			return -1
		}
		if a.Seq > b.Seq {
			return 1
		}
		return 0
	})
	return out, nil
}

func (r *autoQueueTestRepo) ListAutoHandoffQueueByOwner(ctx context.Context, ownerUserID int64) ([]domain.AutoHandoffQueueEntry, error) {
	all, err := r.ListAutoHandoffQueue(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.AutoHandoffQueueEntry
	for _, e := range all {
		if e.OwnerUserID == ownerUserID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *autoQueueTestRepo) GetOwnerLastAutoHandoffAt(_ context.Context, ownerUserID int64) (*time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var lastAuto *time.Time
	for _, h := range r.handoffs {
		if h.TriggerKind == domain.HandoffTriggerAuto && h.OwnerUserID != nil && *h.OwnerUserID == ownerUserID {
			if lastAuto == nil || h.RequestedAt.After(*lastAuto) {
				ts := h.RequestedAt
				lastAuto = &ts
			}
		}
	}
	return lastAuto, nil
}

type autoQueueTestHarness struct {
	ctx      context.Context
	clk      *stubClock
	eph      *autoQueueEphemeral
	sessRepo *lot1aSessionRepo
	repo     *autoQueueTestRepo
	svc      *Service
}

func newAutoQueueTestHarness(t *testing.T, now time.Time) *autoQueueTestHarness {
	t.Helper()
	base := newWakeTestHarness(t, "claude-opus-5-5", "high")
	sessions := &lot1aSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			101: {Session: domain.Session{ID: 101, AgentID: 11, Code: "s101", Adapter: "claude-code", LastSeenAt: now}, AgentName: "dev1", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			102: {Session: domain.Session{ID: 102, AgentID: 12, Code: "s102", Adapter: "claude-code", LastSeenAt: now}, AgentName: "dev2", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			103: {Session: domain.Session{ID: 103, AgentID: 13, Code: "s103", Adapter: "claude-code", LastSeenAt: now}, AgentName: "dev3", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			104: {Session: domain.Session{ID: 104, AgentID: 14, Code: "s104", Adapter: "claude-code", LastSeenAt: now}, AgentName: "dev4", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			201: {Session: domain.Session{ID: 201, AgentID: 21, Code: "s201", Adapter: "claude-code", LastSeenAt: now}, AgentName: "other", AgentType: "claude-code", MachineID: 20, MachineName: "otherbox", OwnerUserID: 2},
		},
	}
	repo := &autoQueueTestRepo{
		hibernateWakeTestRepo: base.repo,
		sessions:              sessions,
		autoCfgs: map[int64]domain.UserAutoSuccessorConfig{
			1: {Enabled: true, Threshold: 300000},
			2: {Enabled: true, Threshold: 300000},
		},
	}
	repo.toolAccounts = append(repo.toolAccounts, domain.ToolAccount{
		ID: 30, OwnerUserID: 2, Provider: "anthropic", Label: "Owner2", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid,
	})
	repo.installations = append(repo.installations, domain.Installation{
		ID: 3, MachineID: 20, MachineName: "otherbox", Tool: "claude-code", ToolAccountID: func() *int64 { v := int64(30); return &v }(),
		Capabilities: []byte(`{"state":"confirmed"}`),
	})
	clk := &stubClock{now: now}
	eph := newAutoQueueEphemeral()
	svc := buildAutoQueueService(repo, sessions, eph, clk)
	return &autoQueueTestHarness{
		ctx:      context.Background(),
		clk:      clk,
		eph:      eph,
		sessRepo: sessions,
		repo:     repo,
		svc:      svc,
	}
}

func buildAutoQueueService(repo *autoQueueTestRepo, sessions *lot1aSessionRepo, eph *autoQueueEphemeral, clk *stubClock) *Service {
	st := lot1aStores(repo.lot1aOrchRepo)
	st.ConnectorTelemetry = repo
	st.HandoffRelay = repo
	st.HandoffCore = repo
	st.AutoHandoffQueue = repo
	st.HandoffReminders = nil
	st.Installations, st.ToolAccounts = repo, repo
	st.launches.Installations, st.launches.ToolAccounts = repo, repo
	st.accounts.Installations, st.accounts.InstallAccounts, st.accounts.ToolAccounts = repo, repo, repo
	svc := newTestService(stubTxManager{}, st, nil, sessions, &recordingEventBus{}, clk)
	svc.SetEphemeralStore(eph)
	return svc
}

func pushAutoQueueMetric(t *testing.T, h *autoQueueTestHarness, ownerID, machineID, sessionID int64, used int, inTurn bool) runtimeapp.ConnectorSessionAck {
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
			Nature:      "fill",
			MetricState: "ok",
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

func TestAutoHandoffQueueFIFOArrivalOrderAndOwnerIsolation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	h := newAutoQueueTestHarness(t, now)

	if ack := pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false); !ack.AutoHandoffTriggered {
		t.Fatal("first session 101 must trigger immediately")
	}

	h.clk.now = now.Add(10 * time.Second)
	if ack := pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false); ack.AutoHandoffTriggered {
		t.Fatal("session 102 must wait for owner 1's pace")
	}
	h.clk.now = now.Add(20 * time.Second)
	if ack := pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false); ack.AutoHandoffTriggered {
		t.Fatal("session 103 must wait for owner 1's pace")
	}
	h.clk.now = now.Add(30 * time.Second)
	if ack := pushAutoQueueMetric(t, h, 1, 10, 102, 172000, false); ack.AutoHandoffTriggered {
		t.Fatal("repeated metric for 102 must still wait")
	}

	if ack := pushAutoQueueMetric(t, h, 2, 20, 201, 170000, false); !ack.AutoHandoffTriggered {
		t.Fatal("owner 2's session 201 must not be delayed by owner 1")
	}

	h.clk.now = now.Add(55 * time.Second)
	if n, err := h.svc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 0 {
		t.Fatalf("DrainAutoHandoffQueue before pace opens = (%d, %v), want (0, nil)", n, err)
	}

	h.clk.now = now.Add(60 * time.Second)
	if ack := pushAutoQueueMetric(t, h, 1, 10, 104, 170000, false); ack.AutoHandoffTriggered {
		t.Fatal("newcomer 104 must not jump ahead of queued session 102")
	}

	h.clk.now = now.Add(120 * time.Second)
	if n, err := h.svc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 1 {
		t.Fatalf("DrainAutoHandoffQueue at +120s = (%d, %v), want (1, nil)", n, err)
	}
	h.clk.now = now.Add(180 * time.Second)
	if n, err := h.svc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 1 {
		t.Fatalf("DrainAutoHandoffQueue at +180s = (%d, %v), want (1, nil)", n, err)
	}

	wantOrder := []int64{101, 201, 102, 103, 104}
	if !slices.Equal(h.repo.launched, wantOrder) {
		t.Fatalf("launch order = %v, want %v", h.repo.launched, wantOrder)
	}
}

func TestAutoHandoffQueueSkipsInTurnEndedAndUnderThresholdImmediately(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)

	t.Run("session back at work in_turn is popped and next leaves immediately", func(t *testing.T) {
		t.Parallel()
		h := newAutoQueueTestHarness(t, now)
		_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
		h.clk.now = now.Add(10 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
		h.clk.now = now.Add(20 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

		h.clk.now = now.Add(30 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, true)

		h.clk.now = now.Add(60 * time.Second)
		n, err := h.svc.DrainAutoHandoffQueue(h.ctx)
		if err != nil || n != 1 {
			t.Fatalf("DrainAutoHandoffQueue = (%d, %v), want (1, nil)", n, err)
		}
		if !slices.Equal(h.repo.launched, []int64{101, 103}) {
			t.Fatalf("launched = %v, want [101 103]", h.repo.launched)
		}
		rem, _ := h.repo.ListAutoHandoffQueueByOwner(h.ctx, 1)
		if len(rem) != 0 {
			t.Fatalf("queue must be empty after popping 102 and launching 103, got %+v", rem)
		}
	})

	t.Run("session back at work via working activity is popped immediately", func(t *testing.T) {
		t.Parallel()
		h := newAutoQueueTestHarness(t, now)
		_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
		h.clk.now = now.Add(10 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
		h.clk.now = now.Add(20 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

		_ = h.eph.UpsertPresence(h.ctx, ports.SessionPresence{SessionID: 102, ActivityState: "working"}, time.Minute)

		h.clk.now = now.Add(60 * time.Second)
		n, err := h.svc.DrainAutoHandoffQueue(h.ctx)
		if err != nil || n != 1 {
			t.Fatalf("DrainAutoHandoffQueue = (%d, %v), want (1, nil)", n, err)
		}
		if !slices.Equal(h.repo.launched, []int64{101, 103}) {
			t.Fatalf("launched = %v, want [101 103]", h.repo.launched)
		}
	})

	t.Run("ended session is popped and next leaves immediately", func(t *testing.T) {
		t.Parallel()
		h := newAutoQueueTestHarness(t, now)
		_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
		h.clk.now = now.Add(10 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
		h.clk.now = now.Add(20 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

		endedAt := now.Add(25 * time.Second)
		s102 := h.sessRepo.sessions[102]
		s102.EndedAt = &endedAt
		h.sessRepo.sessions[102] = s102

		h.clk.now = now.Add(60 * time.Second)
		n, err := h.svc.DrainAutoHandoffQueue(h.ctx)
		if err != nil || n != 1 {
			t.Fatalf("DrainAutoHandoffQueue = (%d, %v), want (1, nil)", n, err)
		}
		if !slices.Equal(h.repo.launched, []int64{101, 103}) {
			t.Fatalf("launched = %v, want [101 103]", h.repo.launched)
		}
	})

	t.Run("session back under threshold is popped and next leaves immediately", func(t *testing.T) {
		t.Parallel()
		h := newAutoQueueTestHarness(t, now)
		_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
		h.clk.now = now.Add(10 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
		h.clk.now = now.Add(20 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

		h.clk.now = now.Add(30 * time.Second)
		low := 50000
		_ = h.repo.UpsertSessionMetrics(h.ctx, domain.SessionMetricRecord{
			SessionID: 102, ContextUsed: &low, Nature: "fill", MetricState: "ok",
		})

		h.clk.now = now.Add(60 * time.Second)
		n, err := h.svc.DrainAutoHandoffQueue(h.ctx)
		if err != nil || n != 1 {
			t.Fatalf("DrainAutoHandoffQueue = (%d, %v), want (1, nil)", n, err)
		}
		if !slices.Equal(h.repo.launched, []int64{101, 103}) {
			t.Fatalf("launched = %v, want [101 103]", h.repo.launched)
		}
	})

	t.Run("blocked session is popped and next leaves immediately", func(t *testing.T) {
		t.Parallel()
		h := newAutoQueueTestHarness(t, now)
		_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
		h.clk.now = now.Add(10 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
		h.clk.now = now.Add(20 * time.Second)
		_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

		h.repo.mu.Lock()
		h.repo.handoffs[102] = domain.Handoff{ID: 999, SessionID: 102, State: domain.HandoffStateNote}
		h.repo.mu.Unlock()

		h.clk.now = now.Add(60 * time.Second)
		n, err := h.svc.DrainAutoHandoffQueue(h.ctx)
		if err != nil || n != 1 {
			t.Fatalf("DrainAutoHandoffQueue = (%d, %v), want (1, nil)", n, err)
		}
		if !slices.Equal(h.repo.launched, []int64{101, 103}) {
			t.Fatalf("launched = %v, want [101 103]", h.repo.launched)
		}
	})
}

func TestAutoHandoffQueueServerRestartRecovery(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 16, 0, 0, 0, time.UTC)
	h := newAutoQueueTestHarness(t, now)

	_ = pushAutoQueueMetric(t, h, 1, 10, 101, 170000, false)
	h.clk.now = now.Add(10 * time.Second)
	_ = pushAutoQueueMetric(t, h, 1, 10, 102, 170000, false)
	h.clk.now = now.Add(20 * time.Second)
	_ = pushAutoQueueMetric(t, h, 1, 10, 103, 170000, false)

	restartedClk := &stubClock{now: now.Add(30 * time.Second)}
	restartedEph := newAutoQueueEphemeral()
	restartedSvc := buildAutoQueueService(h.repo, h.sessRepo, restartedEph, restartedClk)

	if n, err := restartedSvc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 0 {
		t.Fatalf("DrainAutoHandoffQueue after restart at +30s = (%d, %v), want (0, nil)", n, err)
	}

	restartedClk.now = now.Add(60 * time.Second)
	if n, err := restartedSvc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 1 {
		t.Fatalf("DrainAutoHandoffQueue after restart at +60s = (%d, %v), want (1, nil)", n, err)
	}
	restartedClk.now = now.Add(120 * time.Second)
	if n, err := restartedSvc.DrainAutoHandoffQueue(h.ctx); err != nil || n != 1 {
		t.Fatalf("DrainAutoHandoffQueue after restart at +120s = (%d, %v), want (1, nil)", n, err)
	}

	if !slices.Equal(h.repo.launched, []int64{101, 102, 103}) {
		t.Fatalf("launch order across restart = %v, want [101 102 103]", h.repo.launched)
	}
}
