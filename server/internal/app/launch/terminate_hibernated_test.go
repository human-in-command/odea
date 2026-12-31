package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestTerminateHibernatedSession(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
	cases := map[string]struct {
		endedAt    *time.Time
		hibernated bool
		refused    bool
	}{
		"woke up":      {refused: true},
		"ended":        {endedAt: &now, refused: true},
		"still asleep": {endedAt: &now, hibernated: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := &endWritersSessionStub{detail: domain.SessionDetail{
				Session:     domain.Session{ID: 101, Code: "c101", Adapter: "gemini", LastSeenAt: now, EndedAt: tc.endedAt},
				MachineID:   5,
				OwnerUserID: 1,
			}}
			actions := &endWritersOrchStub{hibernated: tc.hibernated, abandonMoved: true}
			_, err := newEndWritersTestService(actions, sessions, now).TerminateHibernatedSession(context.Background(), actor, 101, "")
			var refusal *domain.Refusal
			if tc.refused {
				if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSessionNotHibernated {
					t.Fatalf("err = %v, want %s", err, apiv3.CodeSessionNotHibernated)
				}
				if len(actions.created) != 0 {
					t.Fatalf("created %d actions, want none", len(actions.created))
				}
				return
			}
			if err != nil || len(actions.created) != 1 {
				t.Fatalf("err = %v, %d actions, want one", err, len(actions.created))
			}
		})
	}
}
