package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type survivingHandoffOrchStub struct {
	*endWritersOrchStub
	deposited    bool
	abandonMoved bool
}

func (o *survivingHandoffOrchStub) DepositedHandoffExists(_ context.Context, _ int64) (bool, error) {
	return o.deposited, nil
}

func (o *survivingHandoffOrchStub) AbandonDepositedHandoff(_ context.Context, _ int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	return o.abandonMoved, nil
}

func TestTerminateSessionCancelsSurvivingDepositedHandoffOnEndedSession(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	endedAt := now.Add(-5 * time.Minute)
	sessStub := &endWritersSessionStub{
		detail: domain.SessionDetail{
			Session: domain.Session{
				ID:        42,
				AgentID:   7,
				Code:      "s42xx",
				Adapter:   "gemini",
				EndedAt:   &endedAt,
				EndReason: apiv3.SessionEndSessionLeft,
			},
			AgentName:   "dev",
			AgentType:   "gemini",
			MachineID:   1,
			MachineName: "host",
			OwnerUserID: 1,
		},
	}
	orchStub := &survivingHandoffOrchStub{
		endWritersOrchStub: &endWritersOrchStub{},
		deposited:          true,
		abandonMoved:       true,
	}
	svc := newTestService(stubTxManager{}, Stores{
		Actions:             orchStub,
		SpawnActions:        orchStub,
		Authz:               orchStub,
		WarmHibernateCancel: orchStub,
		Handoffs:            orchStub,
		Launches:            orchStub,
	}, lot1aAccountStores(nil), nil, sessStub, nil, &recordingEventBus{}, &stubClock{now: now})
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if _, err := svc.TerminateHibernatedSession(context.Background(), owner, 42, "stop"); err == nil {
		t.Fatal("TerminateHibernatedSession must refuse non-hibernated surviving handoff")
	} else {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSessionNotHibernated {
			t.Fatalf("TerminateHibernatedSession err = %v, want session_not_hibernated", err)
		}
	}

	orchStub.abandonMoved = false
	if _, err := svc.TerminateSession(context.Background(), owner, 42, "owner stop"); err == nil {
		t.Fatal("TerminateSession must return 409 session_waking when handoff launch already claimed the row")
	} else {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSessionWaking {
			t.Fatalf("claimed handoff err = %v, want session_waking", err)
		}
	}
	if len(sessStub.closedReasons) != 0 {
		t.Fatalf("CloseSession must not run when handoff was already claimed: %v", sessStub.closedReasons)
	}

	orchStub.abandonMoved = true
	act, err := svc.TerminateSession(context.Background(), owner, 42, "owner stop")
	if err != nil {
		t.Fatalf("TerminateSession on ended session with surviving handoff: %v", err)
	}
	if act.State != domain.ActionStateDone {
		t.Fatalf("action state = %q, want done (agora_seul)", act.State)
	}
	if len(sessStub.closedReasons) != 1 || sessStub.closedReasons[0] != apiv3.SessionEndStopRequested {
		t.Fatalf("CloseSession reasons = %v, want [stop_requested]", sessStub.closedReasons)
	}
}
