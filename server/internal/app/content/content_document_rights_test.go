package content

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type personalThreads struct {
	contentports.ThreadScopeRepository
	ownerUserID int64
}

func (p personalThreads) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := p.ownerUserID
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}, nil
}

func (personalThreads) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type teamThreads struct {
	personalThreads
	member bool
}

func (t teamThreads) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	teamID := int64(7)
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &teamID}, nil
}

func (t teamThreads) IsNonGuestTeamMember(context.Context, int64, int64) (bool, error) {
	return t.member, nil
}

func TestRequireDocumentEditorFollowsThreadActionRule(t *testing.T) {
	t.Parallel()

	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	cases := []struct {
		name    string
		threads contentports.ThreadScopeRepository
		actor   domain.Actor
		allowed bool
	}{
		{"owner of a personal thread", personalThreads{ownerUserID: 1}, operator, true},
		{"personal thread of someone else", personalThreads{ownerUserID: 2}, operator, false},
		{"member of the team", teamThreads{member: true}, operator, true},
		{"outside the team", teamThreads{}, operator, false},
		{"agent keeps the rules of the gesture", nil, domain.Actor{Kind: domain.ActorSession, AgentID: 3}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(nil, Stores{Threads: tc.threads}, nil, nil, domain.SecretKeyRing{})
			err := svc.RequireDocumentEditor(context.Background(), tc.actor, 10)
			if tc.allowed {
				if err != nil {
					t.Fatalf("RequireDocumentEditor: %v", err)
				}
				return
			}
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Code != apiv3.CodeThreadNotOperable {
				t.Fatalf("RequireDocumentEditor = %v, want %s", err, apiv3.CodeThreadNotOperable)
			}
		})
	}
}

type ownedThreads struct {
	personalThreads
	owners map[int64]int64
}

func (o ownedThreads) GetThreadSummary(ctx context.Context, threadID int64) (domain.ThreadSummary, error) {
	return personalThreads{ownerUserID: o.owners[threadID]}.GetThreadSummary(ctx, threadID)
}

func TestAnAttachedDeckIsEditedUnderTheRuleOfTheThreadItIsChangedFrom(t *testing.T) {
	t.Parallel()

	const origin, attached = int64(20), int64(10)
	svc := NewService(nil, Stores{Threads: ownedThreads{owners: map[int64]int64{origin: 2, attached: 1}}}, nil, nil, domain.SecretKeyRing{})
	deck := domain.Deck{ID: 5, ThreadID: origin, OriginThreadID: origin, AccessMode: domain.DeckAccessModeEdit}
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if err := svc.CanEditDeckInThread(context.Background(), operator, attached, deck); err != nil {
		t.Fatalf("from their own thread: %v", err)
	}
	var ref *domain.Refusal
	err := svc.CanEditDeckInThread(context.Background(), operator, origin, deck)
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeThreadNotOperable {
		t.Fatalf("from the thread of someone else = %v, want %s", err, apiv3.CodeThreadNotOperable)
	}
}
