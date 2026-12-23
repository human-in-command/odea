package content

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type outsideThreadStub struct {
	contentports.ThreadScopeRepository
	thread domain.ThreadSummary
	scoped bool
}

func (r outsideThreadStub) GetThreadSummary(context.Context, int64) (domain.ThreadSummary, error) {
	return r.thread, nil
}

func (outsideThreadStub) IsThreadParticipant(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r outsideThreadStub) HasSessionTeamThreadScope(context.Context, int64, int64, int64, *int64) (bool, error) {
	return r.scoped, nil
}

func TestContentOutsideThread(t *testing.T) {
	t.Parallel()
	owner, other, team := int64(1), int64(2), int64(5)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	cases := []struct {
		name   string
		thread domain.ThreadSummary
		scoped bool
		code   apiv3.RefusalCode
	}{
		{"owner", domain.ThreadSummary{ID: 9, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}, false, apiv3.CodeNotParticipant},
		{"team member", domain.ThreadSummary{ID: 9, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "team"}, true, apiv3.CodeNotParticipant},
		{"another owner", domain.ThreadSummary{ID: 9, Scope: domain.ThreadScopePersonal, OwnerUserID: &other}, false, apiv3.CodeNotFound},
		{"outside the team", domain.ThreadSummary{ID: 9, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "team"}, false, apiv3.CodeNotFound},
		{"thread for participants", domain.ThreadSummary{ID: 9, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "participants"}, true, apiv3.CodeNotFound},
	}
	for _, tc := range cases {
		svc := NewService(nil, Stores{Threads: outsideThreadStub{thread: tc.thread, scoped: tc.scoped}}, nil, nil, domain.SecretKeyRing{})
		_, read := svc.requireThreadReadableSession(context.Background(), actor, 9, tc.thread)
		_, secret := svc.humanSecretEntrustThread(context.Background(), actor, 9)
		for path, got := range map[string]error{"read": read, "secret": secret} {
			var ref *domain.Refusal
			if !errors.As(got, &ref) || ref.Code != tc.code {
				t.Errorf("%s, %s: got %v, want %s", tc.name, path, got, tc.code)
			}
		}
	}
}
