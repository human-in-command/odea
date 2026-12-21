package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type endWritersSessionStub struct {
	sessionports.Lifecycle
	sessionports.Queries
	detail         domain.SessionDetail
	openTerminate  *domain.Action
	findOpenErr    error
	closedReasons  []apiv3.SessionEndReason
	replacedReason []apiv3.SessionEndReason
}

func (s *endWritersSessionStub) FindActiveSessionByKey(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (s *endWritersSessionStub) PatchSession(context.Context, int64, *string, bool, time.Time) (domain.SessionDetail, error) {
	return s.detail, nil
}

func (s *endWritersSessionStub) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s.detail.ID != id {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return s.detail, nil
}

func (s *endWritersSessionStub) FindOpenTerminateAction(_ context.Context, _ int64) (*domain.Action, error) {
	if s.findOpenErr != nil {
		return nil, s.findOpenErr
	}
	return s.openTerminate, nil
}

func (s *endWritersSessionStub) CloseSession(_ context.Context, _ int64, reason apiv3.SessionEndReason, now time.Time) (domain.SessionDetail, error) {
	s.closedReasons = append(s.closedReasons, reason)
	s.detail.EndedAt = &now
	s.detail.EndReason = reason
	return s.detail, nil
}

func (s *endWritersSessionStub) ReplaceHibernatedEndReason(_ context.Context, _ int64, reason apiv3.SessionEndReason) error {
	s.replacedReason = append(s.replacedReason, reason)
	s.detail.EndReason = reason
	return nil
}

type endWritersWorkerRepoStub struct {
	ports.WorkerRepository
	created []domain.Action
	nextID  int64
}

func (w *endWritersWorkerRepoStub) FindSpawnActionForSession(_ context.Context, _ int64, _ int64, _ string) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}

func (w *endWritersWorkerRepoStub) CreateWorkerAction(_ context.Context, a domain.Action) (domain.Action, error) {
	w.nextID++
	a.ID = w.nextID
	w.created = append(w.created, a)
	return a, nil
}

func (w *endWritersWorkerRepoStub) CompletePendingHandoffEnd(_ context.Context, _ int64, _ string, _ *int64) (bool, error) {
	return true, nil
}

func (w *endWritersWorkerRepoStub) ClearSessionWithoutThreadWarnedAt(_ context.Context, _ int64) error {
	return nil
}

func (w *endWritersWorkerRepoStub) InsertSystemMessage(_ context.Context, _ int64, _, _ string, _ []byte, _, _ *int64, _ time.Time) (int64, bool, error) {
	return 1, true, nil
}

func TestCloseSessionObservedEndRule(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "box"}

	for _, openCode := range apiv3.WrittenSessionEndReasons() {
		t.Run("open stop wins/"+string(openCode), func(t *testing.T) {
			rawParams, _ := json.Marshal(map[string]any{"end_reason": string(openCode)})
			sessStub := &endWritersSessionStub{
				detail: domain.SessionDetail{
					Session:     domain.Session{ID: 55, Code: "s55"},
					MachineID:   10,
					OwnerUserID: 1,
				},
				openTerminate: &domain.Action{
					ID:         9,
					Type:       domain.ActionTypeSessionTerminate,
					State:      domain.ActionStateRequested,
					Parameters: rawParams,
				},
			}
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
			closed, err := svc.CloseSession(ctx, actor, 55, "detached")
			if err != nil {
				t.Fatalf("CloseSession: %v", err)
			}
			if closed.EndReason != openCode {
				t.Fatalf("EndReason = %q, want %q", closed.EndReason, openCode)
			}
		})
	}

	t.Run("no open terminate writes session_left ignoring free-text reason", func(t *testing.T) {
		for _, rawNote := range []string{"", "detached", "restarted", "expired", "operator note"} {
			sessStub := &endWritersSessionStub{
				detail: domain.SessionDetail{
					Session:     domain.Session{ID: 56, Code: "s56"},
					MachineID:   10,
					OwnerUserID: 1,
				},
			}
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
			closed, err := svc.CloseSession(ctx, actor, 56, rawNote)
			if err != nil {
				t.Fatalf("CloseSession(%q): %v", rawNote, err)
			}
			if closed.EndReason != apiv3.SessionEndSessionLeft {
				t.Fatalf("CloseSession(%q) EndReason = %q, want %q", rawNote, closed.EndReason, apiv3.SessionEndSessionLeft)
			}
		}
	})

	t.Run("open terminate missing or invalid end_reason returns error", func(t *testing.T) {
		for _, params := range []string{`{}`, `{"end_reason":"detached"}`, `{"end_reason":"banana"}`} {
			sessStub := &endWritersSessionStub{
				detail: domain.SessionDetail{
					Session:     domain.Session{ID: 57, Code: "s57"},
					MachineID:   10,
					OwnerUserID: 1,
				},
				openTerminate: &domain.Action{
					ID:         11,
					Type:       domain.ActionTypeSessionTerminate,
					State:      domain.ActionStateRequested,
					Parameters: json.RawMessage(params),
				},
			}
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
			if _, err := svc.CloseSession(ctx, actor, 57, ""); err == nil {
				t.Fatalf("CloseSession with params %s succeeded, want error", params)
			}
			if len(sessStub.closedReasons) != 0 {
				t.Fatalf("CloseSession must not close on invalid open terminate params, got %v", sessStub.closedReasons)
			}
		}
	})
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
	wSvc := NewWorkerService(stubTxManager{}, wRepo, nil, nil, &stubClock{now: now}, nil, WorkerConfig{})

	var act domain.Action
	var done bool
	if err := wSvc.launchPendingHandoffEnd(ctx, ports.WorkerPendingHandoffEnd{
		ID: 12, SessionID: 201, MachineID: 5, Adapter: "gemini", Code: "c201",
	}, now, &act, &done); err != nil {
		t.Fatalf("launchPendingHandoffEnd: %v", err)
	}
	assertActionReason(t, act, apiv3.SessionEndHandoff)

	if _, err := wSvc.requestThreadlessTermination(ctx, ports.WorkerThreadlessSession{
		SessionID: 202, MachineID: 5, Adapter: "gemini", Code: "c202",
	}, "dev@box#c202", now); err != nil {
		t.Fatalf("requestThreadlessTermination: %v", err)
	}
	assertActionReason(t, wRepo.created[len(wRepo.created)-1], apiv3.SessionEndStopRequested)

	if _, err := wSvc.endDuplicateRelaunchSession(ctx, creditBlockedSession{
		tool: "gemini",
		sess: ports.WorkerCreditSession{SessionID: 203, MachineID: 5, AgentName: "dev", MachineName: "box", Code: "c203"},
	}, now); err != nil {
		t.Fatalf("endDuplicateRelaunchSession: %v", err)
	}
	assertActionReason(t, wRepo.created[len(wRepo.created)-1], apiv3.SessionEndFailed)
}
