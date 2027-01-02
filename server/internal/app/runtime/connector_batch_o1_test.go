package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
)

type o1CountingRepo struct {
	runtimeports.ConnectorBatchRepository
	runtimeports.ConnectorTelemetryRepository
	runtimeports.PermissionWaitRepository
	runtimeports.PermissionRequestLifecycleRepository
	runtimeports.CompactionLifecycleRepository

	guards map[int64]runtimeports.ConnectorSessionGuard

	guardCalls             int
	convBaselineCalls      int
	singleBaselineCalls    int
	metricsBatchCalls      int
	metricsSingleCalls     int
	minutesBatchCalls      int
	minutesSingleCalls     int
	listMeasuresCalls      int
	lockRowsCalls          int
	lockedIDs              [][]int64
	listWaitsBatchCalls    int
	listRequestsBatchCalls int
}

func (r *o1CountingRepo) GetConnectorSessionGuards(_ context.Context, ids []int64) (map[int64]runtimeports.ConnectorSessionGuard, error) {
	r.guardCalls++
	out := make(map[int64]runtimeports.ConnectorSessionGuard, len(ids))
	for _, id := range ids {
		if g, ok := r.guards[id]; ok {
			out[id] = g
		}
	}
	return out, nil
}

func (r *o1CountingRepo) GetConversationTokenBaselines(context.Context, []int64) (map[int64]*domain.SessionTokenBaseline, error) {
	r.convBaselineCalls++
	return map[int64]*domain.SessionTokenBaseline{}, nil
}

func (r *o1CountingRepo) GetSessionTokenBaseline(context.Context, int64) (*domain.SessionTokenBaseline, error) {
	r.singleBaselineCalls++
	return nil, nil
}

func (r *o1CountingRepo) UpsertSessionMetricsBatch(context.Context, []domain.SessionMetricRecord) error {
	r.metricsBatchCalls++
	return nil
}

func (r *o1CountingRepo) UpsertSessionMetrics(context.Context, domain.SessionMetricRecord) error {
	r.metricsSingleCalls++
	return nil
}

func (r *o1CountingRepo) UpsertActivityMinutesBatch(context.Context, []domain.ActivityMinuteRecord) error {
	r.minutesBatchCalls++
	return nil
}

func (r *o1CountingRepo) UpsertActivityMinute(context.Context, domain.ActivityMinuteRecord) error {
	r.minutesSingleCalls++
	return nil
}

func (r *o1CountingRepo) ListSessionMeasures(_ context.Context, ids []int64) ([]domain.SessionMeasure, error) {
	r.listMeasuresCalls++
	out := make([]domain.SessionMeasure, 0, len(ids))
	measuredAt := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for _, id := range ids {
		used, max := 1000, 10000
		out = append(out, domain.SessionMeasure{
			SessionID: id, AgentType: "opencode", ContextUsed: &used, ContextMax: &max, MeasuredAt: &measuredAt,
		})
	}
	return out, nil
}

func (r *o1CountingRepo) LockSessionRows(_ context.Context, ids []int64) error {
	r.lockRowsCalls++
	cp := append([]int64(nil), ids...)
	r.lockedIDs = append(r.lockedIDs, cp)
	return nil
}

func (r *o1CountingRepo) ListOpenPermissionWaitsBatch(context.Context, []int64) (map[int64][]domain.OpenPermissionWait, error) {
	r.listWaitsBatchCalls++
	return map[int64][]domain.OpenPermissionWait{}, nil
}

func (r *o1CountingRepo) PermissionWaitExistsForKey(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (r *o1CountingRepo) CreatePermissionWait(context.Context, int64, string, *domain.PermissionBlock, time.Time) (int64, error) {
	return 1, nil
}

func (r *o1CountingRepo) ListOpenPermissionRequestsBatch(context.Context, []int64) (map[int64][]domain.PermissionRequest, error) {
	r.listRequestsBatchCalls++
	return map[int64][]domain.PermissionRequest{}, nil
}

type o1CountingEphemeral struct {
	ports.KVStore
	presences        map[int64]ports.SessionPresence
	getPresencesErr  error
	getSingleCalls   int
	getBatchCalls    int
	upsertSingle     int
	upsertBatch      int
	lastBatchWritten []ports.SessionPresence
}

func (e *o1CountingEphemeral) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	e.getSingleCalls++
	if p, ok := e.presences[sessionID]; ok {
		cp := p
		return &cp, nil
	}
	return nil, nil
}

func (e *o1CountingEphemeral) GetPresences(_ context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, error) {
	e.getBatchCalls++
	if e.getPresencesErr != nil {
		return nil, e.getPresencesErr
	}
	out := make(map[int64]ports.SessionPresence, len(sessionIDs))
	for _, id := range sessionIDs {
		if p, ok := e.presences[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (e *o1CountingEphemeral) UpsertPresence(_ context.Context, pres ports.SessionPresence, _ time.Duration) error {
	e.upsertSingle++
	if e.presences == nil {
		e.presences = make(map[int64]ports.SessionPresence)
	}
	e.presences[pres.SessionID] = pres
	return nil
}

func (e *o1CountingEphemeral) UpsertPresencesBatch(_ context.Context, presences []ports.SessionPresence, _ time.Duration) error {
	e.upsertBatch++
	e.lastBatchWritten = append([]ports.SessionPresence(nil), presences...)
	if e.presences == nil {
		e.presences = make(map[int64]ports.SessionPresence)
	}
	for _, pres := range presences {
		e.presences[pres.SessionID] = pres
	}
	return nil
}

func (e *o1CountingEphemeral) DeletePresence(_ context.Context, sessionID int64) error {
	delete(e.presences, sessionID)
	return nil
}

type o1CountingHandoffs struct {
	configCalls      int
	autoBatchCalls   int
	lastAutoItemSize int
}

func (h *o1CountingHandoffs) AutoSuccessorConfig(context.Context, int64) domain.UserAutoSuccessorConfig {
	h.configCalls++
	return domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 100000}
}

func (h *o1CountingHandoffs) MaybeTriggerAutoHandoffs(_ context.Context, _ domain.Actor, items []AutoHandoffMetricItem, _ domain.UserAutoSuccessorConfig, _ time.Time) []bool {
	h.autoBatchCalls++
	h.lastAutoItemSize = len(items)
	return make([]bool, len(items))
}

type o1MetricsCounts struct {
	guards, metricsBatch, metricsSingle, listMeasures      int
	getPresBatch, getPresSingle, upPresBatch, upPresSingle int
	autoConfig, autoBatch                                  int
}

func runMetricsBatch(t *testing.T, count int) (o1MetricsCounts, []ports.Event) {
	t.Helper()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5, MachineName: "box"}
	guards := make(map[int64]runtimeports.ConnectorSessionGuard, count)
	items := make([]ConnectorSessionMetricInput, count)
	inTurnFalse := false
	for i := 0; i < count; i++ {
		sid := int64(100 + i)
		used, max := 10000+i*100, 200000
		guards[sid] = runtimeports.ConnectorSessionGuard{
			SessionID: sid, MachineID: 5, Model: "claude-opus-4", Reasoning: "high",
		}
		items[i] = ConnectorSessionMetricInput{
			SessionID: sid, ContextUsed: &used, ContextMax: &max, InTurn: &inTurnFalse,
			Nature: "fill", MetricState: "ok", Model: "claude-opus-4", Reasoning: "high",
		}
	}
	repo := &o1CountingRepo{guards: guards}
	eph := &o1CountingEphemeral{presences: map[int64]ports.SessionPresence{}}
	handoffs := &o1CountingHandoffs{}
	bus := &recordingEventBus{}
	svc := NewService(stubTxManager{}, Stores{
		ConnectorBatch: repo, ConnectorTelemetry: repo, Compactions: repo,
	}, nil, nil, bus, &stubClock{now: now}, handoffs, quietNeighbours{})
	svc.SetEphemeralStore(eph)

	acks, err := svc.PutConnectorSessionMetrics(context.Background(), actor, items)
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics(N=%d): %v", count, err)
	}
	if len(acks) != count {
		t.Fatalf("acks = %d, want %d", len(acks), count)
	}
	for i, ack := range acks {
		if !ack.Taken {
			t.Fatalf("ack[%d] not taken: %+v", i, ack)
		}
	}
	return o1MetricsCounts{
		guards:        repo.guardCalls,
		metricsBatch:  repo.metricsBatchCalls,
		metricsSingle: repo.metricsSingleCalls,
		listMeasures:  repo.listMeasuresCalls,
		getPresBatch:  eph.getBatchCalls,
		getPresSingle: eph.getSingleCalls,
		upPresBatch:   eph.upsertBatch,
		upPresSingle:  eph.upsertSingle,
		autoConfig:    handoffs.configCalls,
		autoBatch:     handoffs.autoBatchCalls,
	}, bus.events
}

func TestPutConnectorSessionMetricsO1StoreCalls(t *testing.T) {
	t.Parallel()
	counts1, events1 := runMetricsBatch(t, 1)
	counts15, events15 := runMetricsBatch(t, 15)

	if counts1 != counts15 {
		t.Fatalf("store call counts grew with N:\n N=1:  %+v\n N=15: %+v", counts1, counts15)
	}
	want := o1MetricsCounts{
		guards: 1, metricsBatch: 1, metricsSingle: 0, listMeasures: 1,
		getPresBatch: 1, getPresSingle: 0, upPresBatch: 1, upPresSingle: 0,
		autoConfig: 1, autoBatch: 1,
	}
	if counts15 != want {
		t.Fatalf("N=15 counts = %+v, want %+v", counts15, want)
	}
	if len(events1) != 1 || len(events15) != 1 {
		t.Fatalf("expected 1 live event each, got %d and %d", len(events1), len(events15))
	}
	var payload struct {
		Sessions []struct {
			SessionID int64 `json:"session_id"`
			Metrics   struct {
				InTurn *bool `json:"in_turn"`
			} `json:"metrics"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(events15[0].Payload, &payload); err != nil {
		t.Fatalf("unmarshal live metrics payload: %v", err)
	}
	if len(payload.Sessions) != 15 {
		t.Fatalf("live sessions = %d, want 15", len(payload.Sessions))
	}
	for _, sess := range payload.Sessions {
		if sess.Metrics.InTurn == nil || *sess.Metrics.InTurn {
			t.Fatalf("session %d live metrics.in_turn = %v, want false", sess.SessionID, sess.Metrics.InTurn)
		}
	}
}

type o1ActivityCounts struct {
	guards, convBase, singleBase int
	minBatch, minSingle          int
	metBatch, metSingle          int
	waitsBatch, reqsBatch        int
	listMeasures                 int
	getPresBatch, getPresSingle  int
	upPresBatch, upPresSingle    int
}

func runActivityBatch(t *testing.T, count int, withGuardBaseline bool) o1ActivityCounts {
	t.Helper()
	now := time.Date(2026, 12, 22, 10, 0, 30, 0, time.UTC)
	prevAt := now.Add(-30 * time.Second)
	since := now.Add(-5 * time.Second)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5, MachineName: "box"}
	guards := make(map[int64]runtimeports.ConnectorSessionGuard, count)
	presences := make(map[int64]ports.SessionPresence, count)
	items := make([]ConnectorActivityInput, count)
	for i := 0; i < count; i++ {
		sid := int64(200 + i)
		guard := runtimeports.ConnectorSessionGuard{
			SessionID: sid, MachineID: 5, Model: "claude-opus-4", Reasoning: "high",
		}
		if withGuardBaseline {
			guard.TokenBaseline = &domain.SessionTokenBaseline{Input: 100, Output: 50}
		}
		guards[sid] = guard
		presences[sid] = ports.SessionPresence{
			SessionID: sid, ActivityState: "working", ActivityAt: &prevAt,
		}
		state := "working"
		if i%2 == 0 {
			state = "idle"
		}
		inTok, outTok, reqs := int64(200+i), int64(80+i), 3
		items[i] = ConnectorActivityInput{
			SessionID: sid, State: state, Since: &since,
			InputTokens: &inTok, OutputTokens: &outTok, Requests: &reqs,
		}
	}
	repo := &o1CountingRepo{guards: guards}
	eph := &o1CountingEphemeral{presences: presences}
	svc := NewService(stubTxManager{}, Stores{
		ConnectorBatch: repo, ConnectorTelemetry: repo,
		PermissionWaits: repo, PermissionLifecycle: repo,
	}, nil, nil, &recordingEventBus{}, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	svc.SetEphemeralStore(eph)

	acks, err := svc.PutConnectorActivity(context.Background(), actor, items)
	if err != nil {
		t.Fatalf("PutConnectorActivity(N=%d): %v", count, err)
	}
	if len(acks) != count {
		t.Fatalf("acks = %d, want %d", len(acks), count)
	}
	return o1ActivityCounts{
		guards:        repo.guardCalls,
		convBase:      repo.convBaselineCalls,
		singleBase:    repo.singleBaselineCalls,
		minBatch:      repo.minutesBatchCalls,
		minSingle:     repo.minutesSingleCalls,
		metBatch:      repo.metricsBatchCalls,
		metSingle:     repo.metricsSingleCalls,
		waitsBatch:    repo.listWaitsBatchCalls,
		reqsBatch:     repo.listRequestsBatchCalls,
		listMeasures:  repo.listMeasuresCalls,
		getPresBatch:  eph.getBatchCalls,
		getPresSingle: eph.getSingleCalls,
		upPresBatch:   eph.upsertBatch,
		upPresSingle:  eph.upsertSingle,
	}
}

func TestPutConnectorActivityO1StoreCalls(t *testing.T) {
	t.Parallel()

	t.Run("steady_state_with_guard_baselines", func(t *testing.T) {
		counts1 := runActivityBatch(t, 1, true)
		counts15 := runActivityBatch(t, 15, true)
		if counts1 != counts15 {
			t.Fatalf("store call counts grew with N:\n N=1:  %+v\n N=15: %+v", counts1, counts15)
		}
		want := o1ActivityCounts{
			guards: 1, convBase: 0, singleBase: 0,
			minBatch: 1, minSingle: 0, metBatch: 1, metSingle: 0,
			waitsBatch: 1, reqsBatch: 1, listMeasures: 1,
			getPresBatch: 1, getPresSingle: 0, upPresBatch: 1, upPresSingle: 0,
		}
		if counts15 != want {
			t.Fatalf("N=15 counts = %+v, want %+v", counts15, want)
		}
	})

	t.Run("first_push_without_tokens_at_uses_one_fallback_batch", func(t *testing.T) {
		counts1 := runActivityBatch(t, 1, false)
		counts15 := runActivityBatch(t, 15, false)
		if counts1 != counts15 {
			t.Fatalf("store call counts grew with N:\n N=1:  %+v\n N=15: %+v", counts1, counts15)
		}
		if counts15.convBase != 1 || counts15.singleBase != 0 {
			t.Fatalf("expected 1 batch fallback and 0 single baseline calls, got conv=%d single=%d", counts15.convBase, counts15.singleBase)
		}
	})
}

func TestConnectorBatchPresenceReadErrorSkipsWriteAndDuplicateFallback(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5, MachineName: "box"}
	guards := map[int64]runtimeports.ConnectorSessionGuard{
		10: {SessionID: 10, MachineID: 5},
		20: {SessionID: 20, MachineID: 5},
	}

	// #2903: unreadable GetPresences must never overwrite existing presences.
	ephErr := &o1CountingEphemeral{
		getPresencesErr: errors.New("valkey timeout"),
		presences: map[int64]ports.SessionPresence{
			10: {SessionID: 10, Presence: "busy", ActivityState: "working"},
		},
	}
	repo := &o1CountingRepo{guards: guards}
	svc := NewService(stubTxManager{}, Stores{
		ConnectorBatch: repo, ConnectorTelemetry: repo,
		PermissionWaits: repo, PermissionLifecycle: repo,
	}, nil, nil, nil, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	svc.SetEphemeralStore(ephErr)

	if _, err := svc.PutConnectorActivity(context.Background(), actor, []ConnectorActivityInput{
		{SessionID: 10, State: "idle"},
		{SessionID: 20, State: "idle"},
	}); err != nil {
		t.Fatalf("PutConnectorActivity: %v", err)
	}
	if ephErr.upsertBatch != 0 || ephErr.upsertSingle != 0 {
		t.Fatalf("expected 0 presence writes on read error, got batch=%d single=%d", ephErr.upsertBatch, ephErr.upsertSingle)
	}
	if ephErr.presences[10].ActivityState != "working" {
		t.Fatalf("existing presence overwritten: %+v", ephErr.presences[10])
	}

	ephDup := &o1CountingEphemeral{presences: map[int64]ports.SessionPresence{}}
	repoDup := &o1CountingRepo{guards: guards}
	svcDup := NewService(stubTxManager{}, Stores{
		ConnectorBatch: repoDup, ConnectorTelemetry: repoDup,
		PermissionWaits: repoDup, PermissionLifecycle: repoDup,
	}, nil, nil, nil, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	svcDup.SetEphemeralStore(ephDup)

	tok1, tok2 := int64(100), int64(250)
	if _, err := svcDup.PutConnectorActivity(context.Background(), actor, []ConnectorActivityInput{
		{SessionID: 10, State: "working", InputTokens: &tok1},
		{SessionID: 10, State: "idle", InputTokens: &tok2},
	}); err != nil {
		t.Fatalf("PutConnectorActivity duplicate: %v", err)
	}
	if repoDup.singleBaselineCalls != 2 || repoDup.convBaselineCalls != 0 {
		t.Fatalf("duplicate batch must fall back to sequential baselines, got single=%d conv=%d", repoDup.singleBaselineCalls, repoDup.convBaselineCalls)
	}
	if ephDup.upsertSingle != 2 || ephDup.upsertBatch != 0 {
		t.Fatalf("duplicate batch must fall back to sequential presence writes, got single=%d batch=%d", ephDup.upsertSingle, ephDup.upsertBatch)
	}
	if p := ephDup.presences[10]; p.ActivityState != "idle" || p.LastBusyAt == nil {
		t.Fatalf("expected final sequential state idle with preserved LastBusyAt, got %+v", p)
	}

	since := now.Add(-time.Minute)
	repoLock := &o1CountingRepo{guards: map[int64]runtimeports.ConnectorSessionGuard{
		30: {SessionID: 30, MachineID: 5},
		10: {SessionID: 10, MachineID: 5},
		20: {SessionID: 20, MachineID: 5},
	}}
	svcLock := NewService(stubTxManager{}, Stores{
		ConnectorBatch: repoLock, ConnectorTelemetry: repoLock,
		PermissionWaits: repoLock, PermissionLifecycle: repoLock,
	}, nil, nil, nil, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	if _, err := svcLock.PutConnectorActivity(context.Background(), actor, []ConnectorActivityInput{
		{SessionID: 30, State: "waiting", Detail: "perm", Since: &since, Permission: &ConnectorActivityPermission{Tool: "Bash", Description: "run"}},
		{SessionID: 10, State: "waiting", Detail: "perm", Since: &since, Permission: &ConnectorActivityPermission{Tool: "Bash", Description: "run"}},
		{SessionID: 20, State: "waiting", Detail: "perm", Since: &since, Permission: &ConnectorActivityPermission{Tool: "Bash", Description: "run"}},
	}); err != nil {
		t.Fatalf("PutConnectorActivity lock order: %v", err)
	}
	if repoLock.lockRowsCalls != 1 || !reflect.DeepEqual(repoLock.lockedIDs, [][]int64{{10, 20, 30}}) {
		t.Fatalf("LockSessionRows calls=%d ids=%v, want 1 call with [10 20 30]", repoLock.lockRowsCalls, repoLock.lockedIDs)
	}
}
