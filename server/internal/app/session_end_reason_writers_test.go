package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type endWritersSessionStub struct {
	sessionports.Lifecycle
	sessionports.SessionBindings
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
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Bindings: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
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
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Bindings: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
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
			svc := sessionapp.NewService(stubTxManager{}, sessionapp.Stores{Lifecycle: sessStub, Bindings: sessStub, Queries: sessStub}, nil, &stubClock{now: now}, "test")
			if _, err := svc.CloseSession(ctx, actor, 57, ""); err == nil {
				t.Fatalf("CloseSession with params %s succeeded, want error", params)
			}
			if len(sessStub.closedReasons) != 0 {
				t.Fatalf("CloseSession must not close on invalid open terminate params, got %v", sessStub.closedReasons)
			}
		}
	})
}
