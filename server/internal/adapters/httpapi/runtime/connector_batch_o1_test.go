package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
	"odea/shared/apiv3"
)

type httpO1Tx struct{}

func (httpO1Tx) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (httpO1Tx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type httpO1Repo struct {
	runtimeports.ConnectorBatchRepository
	runtimeports.ConnectorTelemetryRepository
	runtimeports.PermissionWaitRepository
	runtimeports.PermissionRequestLifecycleRepository
	runtimeports.CompactionLifecycleRepository
	guards map[int64]runtimeports.ConnectorSessionGuard
}

func (r *httpO1Repo) GetConnectorSessionGuards(context.Context, []int64) (map[int64]runtimeports.ConnectorSessionGuard, error) {
	return r.guards, nil
}
func (r *httpO1Repo) GetConversationTokenBaselines(context.Context, []int64) (map[int64]*domain.SessionTokenBaseline, error) {
	return map[int64]*domain.SessionTokenBaseline{}, nil
}
func (r *httpO1Repo) UpsertSessionMetricsBatch(context.Context, []domain.SessionMetricRecord) error {
	return nil
}
func (r *httpO1Repo) UpsertActivityMinutesBatch(context.Context, []domain.ActivityMinuteRecord) error {
	return nil
}
func (r *httpO1Repo) ListSessionMeasures(context.Context, []int64) ([]domain.SessionMeasure, error) {
	return nil, nil
}
func (r *httpO1Repo) LockSessionRows(context.Context, []int64) error { return nil }
func (r *httpO1Repo) ListOpenPermissionWaitsBatch(context.Context, []int64) (map[int64][]domain.OpenPermissionWait, error) {
	return map[int64][]domain.OpenPermissionWait{}, nil
}
func (r *httpO1Repo) ListOpenPermissionRequestsBatch(context.Context, []int64) (map[int64][]domain.PermissionRequest, error) {
	return map[int64][]domain.PermissionRequest{}, nil
}

type httpO1RuntimeNeighbours struct{}

func (httpO1RuntimeNeighbours) AutoSuccessorConfig(context.Context, int64) domain.UserAutoSuccessorConfig {
	return domain.UserAutoSuccessorConfig{}
}
func (httpO1RuntimeNeighbours) MaybeTriggerAutoHandoffs(_ context.Context, _ domain.Actor, items []runtimeapp.AutoHandoffMetricItem, _ domain.UserAutoSuccessorConfig, _ time.Time) []bool {
	return make([]bool, len(items))
}
func (httpO1RuntimeNeighbours) WaitConnectorEvents(context.Context, domain.Actor, time.Duration) (runtimeapp.ConnectorWaitResult, error) {
	return runtimeapp.ConnectorWaitResult{}, nil
}
func (httpO1RuntimeNeighbours) MaybeRecordLaunchConfigDrift(context.Context, domain.Actor, runtimeapp.ConnectorSessionMetricInput, string, string, time.Time) {
}
func (httpO1RuntimeNeighbours) TerminateSession(context.Context, domain.Actor, int64, string) (domain.Action, error) {
	return domain.Action{}, nil
}

type httpO1HandoffCounter struct {
	finishCalls   int
	reminderCalls int
	lastFinishIDs []int64
	lastRemindIDs []int64
	finishErr     error
	remindErr     error
}

func (c *httpO1HandoffCounter) FinishHandoffsIfIdle(_ context.Context, ids []int64) (int, error) {
	c.finishCalls++
	c.lastFinishIDs = append([]int64(nil), ids...)
	return 0, c.finishErr
}

func (c *httpO1HandoffCounter) MaybeSendHandoffNoteReminders(_ context.Context, ids []int64) (int, error) {
	c.reminderCalls++
	c.lastRemindIDs = append([]int64(nil), ids...)
	return 0, c.remindErr
}

func TestConnectorHTTPIdlePostProcessingCalledOnceAndBestEffort(t *testing.T) {
	t.Parallel()
	const n = 15
	guards := make(map[int64]runtimeports.ConnectorSessionGuard, n)
	metricSessions := make([]connectorSessionMetricRequest, n)
	activitySessions := make([]connectorActivitySessionRequest, n)
	inTurnFalse := false
	for i := 0; i < n; i++ {
		sid := int64(500 + i)
		guards[sid] = runtimeports.ConnectorSessionGuard{SessionID: sid, MachineID: 5}
		metricSessions[i] = connectorSessionMetricRequest{
			SessionID: sid,
			Metrics:   sessionMetricsBody{InTurn: &inTurnFalse},
		}
		activitySessions[i] = connectorActivitySessionRequest{
			SessionID: sid,
			Activity:  &connectorActivityStateRequest{State: "idle"},
		}
	}
	repo := &httpO1Repo{guards: guards}
	nb := httpO1RuntimeNeighbours{}
	rtSvc := runtimeapp.NewService(httpO1Tx{}, runtimeapp.Stores{
		ConnectorBatch: repo, ConnectorTelemetry: repo,
		PermissionWaits: repo, PermissionLifecycle: repo, Compactions: repo,
	}, nil, nil, nil, ports.NewFakeClock(time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)), nb, nb)

	counter := &httpO1HandoffCounter{
		finishErr: errors.New("transient finish failure"),
		remindErr: errors.New("transient reminder failure"),
	}
	mux := http.NewServeMux()
	Register(mux, Deps{
		Runtime:                        rtSvc,
		Handoffs:                       counter,
		PublishSessionTeamUIEventAsync: func(context.Context, []int64, domain.LiveEvent) {},
		ServedVersionForMachine:        func(string) string { return "1.0.0" },
		BuildConnectorAction:           func(context.Context, domain.Action) apiv3.Action { return apiv3.Action{} },
	})
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5, MachineName: "box"}

	bodyM, _ := json.Marshal(connectorSessionsMetricsRequest{Sessions: metricSessions})
	reqM := httptest.NewRequest(http.MethodPut, "/api/v3/connector/sessions/metrics", bytes.NewReader(bodyM))
	reqM = reqM.WithContext(context.WithValue(reqM.Context(), httpx.ActorContextKey{}, actor))
	recM := httptest.NewRecorder()
	mux.ServeHTTP(recM, reqM)
	if recM.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200 (%s)", recM.Code, recM.Body.String())
	}
	if counter.finishCalls != 1 || counter.reminderCalls != 1 || len(counter.lastFinishIDs) != n || len(counter.lastRemindIDs) != n {
		t.Fatalf("metrics idle calls: finish=%d(%d) remind=%d(%d), want 1(%d) each",
			counter.finishCalls, len(counter.lastFinishIDs), counter.reminderCalls, len(counter.lastRemindIDs), n)
	}

	counter.finishCalls, counter.reminderCalls = 0, 0
	counter.lastFinishIDs, counter.lastRemindIDs = nil, nil
	bodyA, _ := json.Marshal(connectorActivityRequest{Sessions: activitySessions})
	reqA := httptest.NewRequest(http.MethodPut, "/api/v3/connector/activity", bytes.NewReader(bodyA))
	reqA = reqA.WithContext(context.WithValue(reqA.Context(), httpx.ActorContextKey{}, actor))
	recA := httptest.NewRecorder()
	mux.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("activity status = %d, want 200 (%s)", recA.Code, recA.Body.String())
	}
	if counter.finishCalls != 1 || counter.reminderCalls != 1 || len(counter.lastFinishIDs) != n || len(counter.lastRemindIDs) != n {
		t.Fatalf("activity idle calls: finish=%d(%d) remind=%d(%d), want 1(%d) each",
			counter.finishCalls, len(counter.lastFinishIDs), counter.reminderCalls, len(counter.lastRemindIDs), n)
	}
}
