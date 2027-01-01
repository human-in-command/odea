package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

type endWritersWorkerRepoStub struct {
	created []domain.Action
	nextID  int64
}

func (w *endWritersWorkerRepoStub) FindSpawnActionForSession(_ context.Context, _ int64, _ int64, _ string) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}

func (w *endWritersWorkerRepoStub) ListOpenActions(_ context.Context) ([]workerports.OrphanAction, error) {
	return nil, nil
}

func (w *endWritersWorkerRepoStub) FailOrphanAction(_ context.Context, _ int64, _ string, _ []byte, _ time.Time) (bool, error) {
	return false, nil
}

func (w *endWritersWorkerRepoStub) CreateWorkerAction(_ context.Context, a domain.Action) (domain.Action, error) {
	w.nextID++
	a.ID = w.nextID
	w.created = append(w.created, a)
	return a, nil
}

func (w *endWritersWorkerRepoStub) ListActiveHandoffs(_ context.Context) ([]workerports.ActiveHandoff, error) {
	return nil, nil
}

func (w *endWritersWorkerRepoStub) AbandonHandoff(_ context.Context, _ int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	return false, nil
}

func (w *endWritersWorkerRepoStub) SilentlyCancelHandoff(_ context.Context, _ int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	return false, nil
}

func (w *endWritersWorkerRepoStub) ListPendingHandoffEnds(_ context.Context) ([]workerports.PendingHandoffEnd, error) {
	return nil, nil
}

func (w *endWritersWorkerRepoStub) CompletePendingHandoffEnd(_ context.Context, _ int64, _ string, _ *int64) (bool, error) {
	return true, nil
}

func (w *endWritersWorkerRepoStub) ListThreadlessSessions(_ context.Context) ([]workerports.ThreadlessSession, error) {
	return nil, nil
}

func (w *endWritersWorkerRepoStub) SetSessionWithoutThreadWarnedAt(_ context.Context, _ int64, _ time.Time) (bool, error) {
	return false, nil
}

func (w *endWritersWorkerRepoStub) ClearSessionWithoutThreadWarnedAt(_ context.Context, _ int64) error {
	return nil
}

func (w *endWritersWorkerRepoStub) ClearWithoutThreadWarnedForActiveThreadSessions(_ context.Context) error {
	return nil
}

func (w *endWritersWorkerRepoStub) GetThreadAudience(_ context.Context, _ int64) (workerports.ThreadAudience, error) {
	return workerports.ThreadAudience{}, nil
}

func (w *endWritersWorkerRepoStub) InsertBreadcrumb(_ context.Context, _ int64, _, _ *int64, _, _ string, _ *int64, _ time.Time) (int64, error) {
	return 0, nil
}

func (w *endWritersWorkerRepoStub) InsertSystemMessage(_ context.Context, _ int64, _, _ string, _ []byte, _, _ *int64, _ time.Time) (int64, bool, error) {
	return 1, true, nil
}

func TestWorkerTerminateCreatorsWriteClosedEndReason(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	assertActionReason := func(t *testing.T, act domain.Action, want apiv3.SessionEndReason) {
		t.Helper()
		var p map[string]any
		if err := json.Unmarshal(act.Parameters, &p); err != nil {
			t.Fatalf("unmarshal parameters: %v", err)
		}
		if p["end_reason"] != string(want) {
			t.Fatalf("action end_reason = %v, want %q", p["end_reason"], want)
		}
	}

	wRepo := &endWritersWorkerRepoStub{}
	wSvc := newTestService(stubTxManager{}, Stores{
		Actions:            wRepo,
		HandoffSweep:       wRepo,
		ThreadlessSessions: wRepo,
		ThreadOutputs:      wRepo,
	}, nil, nil, &stubClock{now: now}, nil, Config{})

	requesterAgentID := int64(7)
	requesterSessionID := int64(8)
	installationID := int64(9)
	var act domain.Action
	var done bool
	if err := wSvc.launchPendingHandoffEnd(ctx, workerports.PendingHandoffEnd{
		ID: 12, SessionID: 201, MachineID: 5, Adapter: "gemini", Code: "c201",
		RequesterKind: "agent", RequesterHandle: "dev@box",
		RequesterAgentID: &requesterAgentID, RequesterSessionID: &requesterSessionID,
		InstallationID: &installationID, SuccessorLabel: "dev@box#c9",
	}, now, &act, &done); err != nil {
		t.Fatalf("launchPendingHandoffEnd: %v", err)
	}
	assertActionReason(t, act, apiv3.SessionEndHandoff)
	if act.RequesterKind != domain.RequesterKindAgent || act.RequesterHandle != "dev@box" ||
		act.RequesterAgentID == nil || *act.RequesterAgentID != requesterAgentID ||
		act.RequesterSessionID == nil || *act.RequesterSessionID != requesterSessionID ||
		act.TargetInstallationID == nil || *act.TargetInstallationID != installationID {
		t.Fatalf("action requester/installation = %+v", act)
	}
	var handoffParams map[string]any
	if err := json.Unmarshal(act.Parameters, &handoffParams); err != nil {
		t.Fatalf("unmarshal parameters: %v", err)
	}
	if handoffParams["reason"] != "handed off to dev@box#c9" {
		t.Fatalf("action reason = %v", handoffParams["reason"])
	}

	if _, err := wSvc.requestThreadlessTermination(ctx, workerports.ThreadlessSession{
		SessionID: 202, MachineID: 5, Adapter: "gemini", Code: "c202",
	}, "dev@box#c202", now); err != nil {
		t.Fatalf("requestThreadlessTermination: %v", err)
	}
	assertActionReason(t, wRepo.created[len(wRepo.created)-1], apiv3.SessionEndStopRequested)

	if _, err := wSvc.endDuplicateRelaunchSession(ctx, creditBlockedSession{
		tool: "gemini",
		sess: workerports.CreditSession{SessionID: 203, MachineID: 5, AgentName: "dev", MachineName: "box", Code: "c203"},
	}, now); err != nil {
		t.Fatalf("endDuplicateRelaunchSession: %v", err)
	}
	assertActionReason(t, wRepo.created[len(wRepo.created)-1], apiv3.SessionEndFailed)
}

func (*endWritersWorkerRepoStub) FreeUnclaimedSeats(context.Context, time.Time, time.Time) (int, error) {
	return 0, nil
}
