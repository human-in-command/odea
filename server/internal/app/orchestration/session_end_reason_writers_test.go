package orchestration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type endWritersSessionStub struct {
	orchestrationports.SessionStore
	detail         domain.SessionDetail
	openTerminate  *domain.Action
	findOpenErr    error
	closedReasons  []apiv3.SessionEndReason
	replacedReason []apiv3.SessionEndReason
}

func (s *endWritersSessionStub) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s.detail.ID != id {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return s.detail, nil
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

type endWritersOrchStub struct {
	orchestrationports.ActionRepository
	orchestrationports.SpawnActionRepository
	orchestrationports.AuthzRepository
	orchestrationports.WarmHibernateCancellationRepository
	orchestrationports.HandoffLifecycleRepository
	orchestrationports.HandoffInventoryRepository
	orchestrationports.HandoffCoreRepository
	orchestrationports.LaunchRepository
	actions          map[int64]domain.Action
	created          []domain.Action
	nextID           int64
	hibernated       bool
	abandonMoved     bool
	removedSessions  []int64
	lastSpawn        *domain.Action
	handoffEndCalled bool
}

func (o *endWritersOrchStub) FindSpawnActionForSession(_ context.Context, _ int64, _ int64, _ string) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}

func (o *endWritersOrchStub) GetSessionLineage(_ context.Context, _ int64) ([]int64, error) {
	return nil, nil
}

func (o *endWritersOrchStub) GetSessionTerminationState(_ context.Context, _ int64) (domain.SessionTerminationState, error) {
	return domain.SessionTerminationState{}, domain.ErrNotFound
}

func (o *endWritersOrchStub) HibernatedHandoffExists(_ context.Context, _ int64) (bool, error) {
	return o.hibernated, nil
}

func (o *endWritersOrchStub) AbandonHibernatedHandoff(_ context.Context, _ int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	return o.abandonMoved, nil
}

func (o *endWritersOrchStub) SilentlyCancelPendingHandoffNotes(_ context.Context, _ int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (int64, error) {
	return 0, nil
}

func (o *endWritersOrchStub) GetBlockingHandoffStateBySession(_ context.Context, _ int64) (domain.HandoffState, error) {
	return "", nil
}

func (o *endWritersOrchStub) RemoveSessionFromOpenThreads(_ context.Context, sessionID int64) error {
	o.removedSessions = append(o.removedSessions, sessionID)
	return nil
}

func (o *endWritersOrchStub) GetSessionLastSpawnAction(_ context.Context, _ int64) (*domain.Action, error) {
	return o.lastSpawn, nil
}

func (o *endWritersOrchStub) GetSessionHandoffMetadata(_ context.Context, _ int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (o *endWritersOrchStub) SetHandoffEnd(_ context.Context, _ int64, _ string, _ *int64) error {
	o.handoffEndCalled = true
	return nil
}

func (o *endWritersOrchStub) CreateAction(_ context.Context, a domain.Action) (domain.Action, error) {
	o.nextID++
	a.ID = o.nextID
	o.created = append(o.created, a)
	return a, nil
}

func (o *endWritersOrchStub) GetActionByID(_ context.Context, id int64) (domain.Action, error) {
	if a, ok := o.actions[id]; ok {
		return a, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (o *endWritersOrchStub) GetActionOwnership(_ context.Context, _ int64) (int64, int64, error) {
	return 10, 1, nil
}

func (o *endWritersOrchStub) CompleteAction(_ context.Context, id int64, state string, result []byte, finishedAt time.Time) (domain.Action, error) {
	a, ok := o.actions[id]
	if !ok {
		return domain.Action{}, domain.ErrNotFound
	}
	a.State = state
	a.Result = result
	a.FinishedAt = &finishedAt
	o.actions[id] = a
	return a, nil
}

func newEndWritersTestService(orchStub *endWritersOrchStub, sessStub orchestrationports.SessionStore, now time.Time) *Service {
	return NewService(stubTxManager{}, Stores{
		Actions:             orchStub,
		SpawnActions:        orchStub,
		Authz:               orchStub,
		WarmHibernateCancel: orchStub,
		Handoffs:            orchStub,
		HandoffInventory:    orchStub,
		HandoffCore:         orchStub,
		Launches:            orchStub,
	}, nil, sessStub, nil, &recordingEventBus{}, &stubClock{now: now})
}

func TestCloseTerminatedSessionAfterResult(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "box"}

	t.Run("uses written end_reason from action parameters", func(t *testing.T) {
		sessStub := &endWritersSessionStub{
			detail: domain.SessionDetail{
				Session:   domain.Session{ID: 77, Code: "s77"},
				MachineID: 10,
			},
		}
		orchStub := &endWritersOrchStub{
			actions: map[int64]domain.Action{
				10: {
					ID:              10,
					Type:            domain.ActionTypeSessionTerminate,
					TargetSessionID: func() *int64 { v := int64(77); return &v }(),
					State:           domain.ActionStateInProgress,
					Parameters:      json.RawMessage(`{"session_id":77,"end_reason":"handoff"}`),
				},
			},
		}
		svc := newEndWritersTestService(orchStub, sessStub, now)
		if _, err := svc.ReportActionResult(ctx, actor, 10, ActionResultInput{State: "done"}); err != nil {
			t.Fatalf("ReportActionResult: %v", err)
		}
		if len(sessStub.closedReasons) != 1 || sessStub.closedReasons[0] != apiv3.SessionEndHandoff {
			t.Fatalf("closedReasons = %v, want [handoff]", sessStub.closedReasons)
		}
	})

	t.Run("rejects missing, legacy, or invalid end_reason without fallback", func(t *testing.T) {
		for _, params := range []string{`{"session_id":77}`, `{"session_id":77,"end_reason":"detached"}`, `{"session_id":77,"end_reason":"banana"}`} {
			sessStub := &endWritersSessionStub{
				detail: domain.SessionDetail{
					Session:   domain.Session{ID: 77, Code: "s77"},
					MachineID: 10,
				},
			}
			orchStub := &endWritersOrchStub{
				actions: map[int64]domain.Action{
					10: {
						ID:              10,
						Type:            domain.ActionTypeSessionTerminate,
						TargetSessionID: func() *int64 { v := int64(77); return &v }(),
						State:           domain.ActionStateInProgress,
						Parameters:      json.RawMessage(params),
					},
				},
			}
			svc := newEndWritersTestService(orchStub, sessStub, now)
			if _, err := svc.ReportActionResult(ctx, actor, 10, ActionResultInput{State: "done"}); err == nil {
				t.Fatalf("ReportActionResult with %s succeeded, want error", params)
			}
			if orchStub.actions[10].State != domain.ActionStateInProgress {
				t.Fatalf("action state = %q after invalid end_reason %s, want %q (must not complete)", orchStub.actions[10].State, params, domain.ActionStateInProgress)
			}
			if len(sessStub.closedReasons) != 0 {
				t.Fatalf("CloseSession must not be called on invalid end_reason %s, got %v", params, sessStub.closedReasons)
			}
		}
	})
}

func TestTerminateCreatorsWriteClosedEndReason(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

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

	t.Run("TerminateSession live and hibernate", func(t *testing.T) {
		liveSess := domain.SessionDetail{
			Session:     domain.Session{ID: 101, Code: "c101", SessionKey: "k101", Adapter: "gemini", LastSeenAt: now},
			AgentName:   "dev",
			MachineID:   5,
			MachineName: "box",
			OwnerUserID: 1,
		}
		orchStub := &endWritersOrchStub{}
		svc := newEndWritersTestService(orchStub, &endWritersSessionStub{detail: liveSess}, now)
		act, err := svc.TerminateSession(ctx, op, 101, "operator stop")
		if err != nil {
			t.Fatalf("TerminateSession: %v", err)
		}
		assertActionReason(t, act, apiv3.SessionEndStopRequested)

		hibAct, err := svc.terminateSessionWithReason(ctx, op, 101, "hibernate", apiv3.SessionEndHibernated)
		if err != nil {
			t.Fatalf("terminateSessionWithReason(hibernated): %v", err)
		}
		assertActionReason(t, hibAct, apiv3.SessionEndHibernated)
	})

	t.Run("endSleepingSession replaces hibernated with stop_requested", func(t *testing.T) {
		sessStub := &endWritersSessionStub{
			detail: domain.SessionDetail{
				Session: domain.Session{ID: 102, Code: "c102", EndedAt: &now, EndReason: apiv3.SessionEndHibernated},
			},
		}
		orchStub := &endWritersOrchStub{hibernated: true, abandonMoved: true}
		svc := newEndWritersTestService(orchStub, sessStub, now)
		act, moved, err := svc.endSleepingSession(ctx, sleepingEndInput{
			SessionID:       102,
			Reason:          "cancel sleep",
			CancelReason:    "sleep cancelled",
			RequesterKind:   "operator",
			RequesterHandle: "owner",
		}, now)
		if err != nil || !moved {
			t.Fatalf("endSleepingSession = (moved=%v, err=%v), want (true, nil)", moved, err)
		}
		assertActionReason(t, act, apiv3.SessionEndStopRequested)
		if len(sessStub.replacedReason) != 1 || sessStub.replacedReason[0] != apiv3.SessionEndStopRequested {
			t.Fatalf("replacedReason = %v, want [stop_requested]", sessStub.replacedReason)
		}
		if len(sessStub.closedReasons) != 1 || sessStub.closedReasons[0] != apiv3.SessionEndStopRequested {
			t.Fatalf("closedReasons = %v, want [stop_requested]", sessStub.closedReasons)
		}
	})

	t.Run("finishOldSession writes handoff", func(t *testing.T) {
		orchStub := &endWritersOrchStub{lastSpawn: &domain.Action{ID: 5}}
		svc := newEndWritersTestService(orchStub, nil, now)
		old := domain.SessionDetail{
			Session:   domain.Session{ID: 103, Code: "c103", SessionKey: "k103", Adapter: "gemini"},
			MachineID: 5,
		}
		end, err := svc.readOldSessionEnd(ctx, old)
		if err != nil {
			t.Fatal(err)
		}
		svc.finishOldSession(ctx, domain.Handoff{ID: 9, RequesterKind: "operator", RequesterHandle: "Odea"}, old, end, "succ", false, now)
		if len(orchStub.created) != 1 {
			t.Fatalf("created = %d, want 1", len(orchStub.created))
		}
		assertActionReason(t, orchStub.created[0], apiv3.SessionEndHandoff)
	})
}
