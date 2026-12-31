package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type failingPresenceEphemeral struct {
	*failoverStubEphemeral
	getErr      error
	getBatchErr error
}

func (e *failingPresenceEphemeral) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	if e.getErr != nil {
		return nil, e.getErr
	}
	if p, ok := e.presences[sessionID]; ok {
		cp := p
		return &cp, nil
	}
	return nil, nil
}

func (e *failingPresenceEphemeral) GetPresences(ctx context.Context, ids []int64) (map[int64]ports.SessionPresence, error) {
	if e.getBatchErr != nil {
		return nil, e.getBatchErr
	}
	return e.failoverStubEphemeral.GetPresences(ctx, ids)
}

func (e *failingPresenceEphemeral) UpsertPresence(_ context.Context, pres ports.SessionPresence, _ time.Duration) error {
	if e.presences == nil {
		e.presences = make(map[int64]ports.SessionPresence)
	}
	e.presences[pres.SessionID] = pres
	return nil
}

func (e *failingPresenceEphemeral) DeletePresence(_ context.Context, sessionID int64) error {
	delete(e.presences, sessionID)
	return nil
}

type recordingWarmHibernateOrch struct {
	fakeWarmHibernateOrchestrator
	requests int
}

func (o *recordingWarmHibernateOrch) RequestHandoff(ctx context.Context, actor domain.Actor, sessionID int64, in handoffapp.RequestHandoffInput) (domain.Handoff, error) {
	o.requests++
	return o.fakeWarmHibernateOrchestrator.RequestHandoff(ctx, actor, sessionID, in)
}

// #2903: a presence read error must not count as idle in finishPendingHandoffEnd,
// while the existing maximum wait of a gentle end still applies.
func TestFinishPendingHandoffEnd_SkipsOnPresenceError_RespectsMaxWait(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &stubWorkerRepo{}
	eph := &failingPresenceEphemeral{
		failoverStubEphemeral: &failoverStubEphemeral{},
		getErr:                errors.New("valkey timeout"),
	}
	cfg := DefaultConfig()
	svc := newTestService(stubTxManager{}, repo.stores(), &recordingEventBus{}, eph, &stubClock{now: now}, logger, cfg)

	pending := workerports.PendingHandoffEnd{
		ID:              10,
		SessionID:       100,
		AgentID:         1,
		MachineID:       2,
		LaunchedByAgora: true,
		WaitEndsAt:      now.Add(-time.Minute),
	}
	done, _, err := svc.finishPendingHandoffEnd(ctx, pending, now)
	if err != nil {
		t.Fatalf("finishPendingHandoffEnd: %v", err)
	}
	if done || len(repo.actions) != 0 {
		t.Fatalf("ended session despite failed presence read: done=%v actions=%+v", done, repo.actions)
	}

	pending.WaitEndsAt = now.Add(-cfg.HandoffGentleEndMaxWait)
	done, _, err = svc.finishPendingHandoffEnd(ctx, pending, now)
	if err != nil {
		t.Fatalf("finishPendingHandoffEnd at max wait: %v", err)
	}
	if !done || len(repo.actions) != 1 {
		t.Fatalf("expected gentle end max wait to force completion: done=%v actions=%+v", done, repo.actions)
	}
}

// #2903: a presence read error must not count as idle in evaluateAndTriggerWarmHibernate.
func TestEvaluateAndTriggerWarmHibernate_SkipsOnPresenceError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &stubWorkerRepo{}
	eph := &failingPresenceEphemeral{
		failoverStubEphemeral: &failoverStubEphemeral{},
		getErr:                errors.New("valkey timeout"),
	}
	svc := newTestService(stubTxManager{}, repo.stores(), &recordingEventBus{}, eph, &stubClock{now: now}, logger, DefaultConfig())
	orch := &recordingWarmHibernateOrch{}
	svc.SetWarmHibernateOrchestrator(orch, orch, orch)

	ctxUsed := 50
	row := workerports.WarmHibernateCandidateRow{
		SessionID:       101,
		OwnerUserID:     1,
		OwnerLogin:      "owner",
		LaunchedByAgora: true,
		StartedAt:       now.Add(-2 * time.Hour),
		MetricNature:    "context",
		ContextUsed:     &ctxUsed,
		Settings:        domain.DefaultWarmHibernateSettings(),
	}
	if svc.evaluateAndTriggerWarmHibernate(ctx, row, "", now) {
		t.Fatal("expected evaluateAndTriggerWarmHibernate to skip when presence read fails")
	}
	if orch.requests != 0 {
		t.Fatalf("expected 0 handoff requests on presence read error, got %d", orch.requests)
	}
}

func TestEvaluateAndTriggerWarmHibernate_InTurnWithDifferentCasing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	eph := &failingPresenceEphemeral{
		failoverStubEphemeral: &failoverStubEphemeral{
			presences: map[int64]ports.SessionPresence{
				101: {SessionID: 101, ActivityState: "Working"},
			},
		},
	}
	repo := &stubWorkerRepo{}
	svc := newTestService(stubTxManager{}, repo.stores(), &recordingEventBus{}, eph, &stubClock{now: now}, logger, DefaultConfig())
	orch := &recordingWarmHibernateOrch{}
	svc.SetWarmHibernateOrchestrator(orch, orch, orch)

	reqCount := 1000000
	row := workerports.WarmHibernateCandidateRow{
		SessionID:              101,
		OwnerUserID:            1,
		OwnerLogin:             "owner",
		LaunchedByAgora:        true,
		StartedAt:              now.Add(-2 * time.Hour),
		HasOpenThread:          true,
		TokensRequestCount:     &reqCount,
		ActivityCumulativeToks: 1 << 40,
		Settings:               domain.DefaultWarmHibernateSettings(),
	}
	if svc.evaluateAndTriggerWarmHibernate(ctx, row, "", now) {
		t.Fatal("expected evaluateAndTriggerWarmHibernate to skip when session is in turn")
	}
	if orch.requests != 0 {
		t.Fatalf("expected 0 handoff requests when session is in turn, got %d", orch.requests)
	}
}

// #2903: a presence read error in threadlessCandidatePresences must leave candidates alone.
func TestRunEndWithoutThreadTick_SkipsOnPresenceError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &stubWorkerRepo{
		threadless: []workerports.ThreadlessSession{
			{
				SessionID:   102,
				AgentID:     1,
				MachineID:   2,
				AgentName:   "agent",
				MachineName: "box",
				Code:        "abc",
			},
		},
	}
	eph := &failingPresenceEphemeral{
		failoverStubEphemeral: &failoverStubEphemeral{},
		getBatchErr:           errors.New("valkey timeout"),
	}
	svc := newTestService(stubTxManager{}, repo.stores(), &recordingEventBus{}, eph, &stubClock{now: now}, logger, DefaultConfig())

	count, err := svc.RunEndWithoutThreadTick(ctx)
	if err != nil {
		t.Fatalf("RunEndWithoutThreadTick: %v", err)
	}
	if count != 0 || len(repo.actions) != 0 || len(repo.sysMessages) != 0 {
		t.Fatalf("acted on threadless session despite failed presence read: count=%d actions=%+v msgs=%+v", count, repo.actions, repo.sysMessages)
	}
}

// #2903: a presence read error in creditSessionPresences must skip the owner without posting a pause notice or switching.
func TestCreditFailover_SkipsOwnerOnPresenceError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo, baseEph := failoverScenario(now)
	eph := &failingPresenceEphemeral{
		failoverStubEphemeral: baseEph,
		getBatchErr:           errors.New("valkey timeout"),
	}
	svc := newTestService(failoverStubTx{}, repo.stores(), nil, eph, &failoverStubClock{now: now}, logger, DefaultConfig())

	if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("RunCreditFailoverTick: %v", err)
	}
	if len(repo.actions) != 0 || len(repo.handoffs) != 0 || repo.sysMsgs != 0 {
		t.Fatalf("acted despite failed presence read: actions=%+v handoffs=%d sysMsgs=%d", repo.actions, len(repo.handoffs), repo.sysMsgs)
	}

	eph.getBatchErr = nil
	if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("next pass: %v", err)
	}
	if len(repo.actions) != 1 || repo.actions[0].Type != domain.ActionTypeSessionSpawn {
		t.Fatalf("expected next pass to switch session, got %+v", repo.actions)
	}
}
