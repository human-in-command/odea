package session

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// A connector cannot declare a session as a human: human-authored messages
// approve the max launch level, so a session must never pass for one.
func TestDeclareSessionRefusesHumanAgentType(t *testing.T) {
	svc := NewService(nil, Stores{}, nil, welcomeTestClock{now: time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)}, "test")
	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 3, UserID: 1}
	for _, agentType := range []string{"human", "Humain", " human ", "humain"} {
		_, err := svc.DeclareSession(context.Background(), actor, DeclareSessionInput{AgentType: agentType, Name: "posing-human"})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 422 {
			t.Fatalf("agent_type %q: want 422 refusal, got %v", agentType, err)
		}
	}
}

// "invite" is the former name of "guest": the public API keeps accepting it and
// only the current name is stored.
func TestDeclareSessionStoresTheCurrentNameOfAFormerAgentType(t *testing.T) {
	repo := &bindStubSessionRepo{}
	svc := NewService(bindStubTxManager{}, Stores{
		Lifecycle: repo, Bindings: repo, Queries: repo, Installations: bindStubInstallLookup{},
	}, nil, bindStubClock{now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}, "test")
	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 3, UserID: 1}
	for _, in := range []DeclareSessionInput{
		{AgentType: "invite", Name: "visitor"},
		{Adapter: " Invite ", Name: "visitor"},
	} {
		if _, err := svc.DeclareSession(context.Background(), actor, in); err != nil {
			t.Fatalf("DeclareSession(%+v): %v", in, err)
		}
	}
	if !slices.Equal(repo.agentTypes, []string{"guest", "guest"}) {
		t.Fatalf("stored agent types = %q, want guest twice", repo.agentTypes)
	}
}
