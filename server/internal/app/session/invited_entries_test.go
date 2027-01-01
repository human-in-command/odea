package session

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type invitationStore struct {
	*bindStubSessionRepo
	waiting []domain.WaitingInvitation
	isHeld  bool
	told    []string
	kept    []int64
}

func (store *invitationStore) ListWaitingInvitations(context.Context, int64, time.Time) ([]domain.WaitingInvitation, error) {
	return store.waiting, nil
}

func (store *invitationStore) HoldInvitation(context.Context, int64, time.Time) (bool, error) {
	isFirst := !store.isHeld
	store.isHeld = true
	return isFirst, nil
}

func (store *invitationStore) TellInviter(_ context.Context, _ int64, line string, _ time.Time) error {
	store.told = append(store.told, line)
	return nil
}

func (store *invitationStore) GetSessionByID(_ context.Context, sessionID int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{Session: domain.Session{ID: sessionID, Code: "ccccc"}, AgentName: "writer", MachineName: "host"}, nil
}

func (store *invitationStore) AcceptPendingInvitations(_ context.Context, _, _ int64, held []int64, _ time.Time) (int, error) {
	store.kept = held
	return len(store.waiting) - len(held), nil
}

type arrivalRule struct {
	expected int64
	asked    []domain.AskedGesture
	stops    int
	needed   *domain.NeededAgreement
}

func (rule *arrivalRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	rule.asked = append(rule.asked, asked)
	if asked.Targets[0].Session == rule.expected {
		return nil
	}
	return &domain.StoppedGesture{Refusal: domain.Conflict(apiv3.CodeStructureRefuses, "The plan does not foresee it.", "Ask."), Needed: rule.needed}
}

func (rule *arrivalRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (rule *arrivalRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	rule.stops++
	return stopped
}

func TestAnInvitationKeptOutIsToldOnceThenTheRightSessionEnters(t *testing.T) {
	store := &invitationStore{bindStubSessionRepo: &bindStubSessionRepo{}, waiting: []domain.WaitingInvitation{{ID: 3, ThreadID: 9, InvitedBy: 1, InviterSession: 40}}}
	rule := &arrivalRule{expected: 52, needed: &domain.NeededAgreement{Why: "The plan does not foresee it."}}
	svc := NewService(bindStubTxManager{}, Stores{Lifecycle: store, Bindings: store, Invitations: store, Queries: store}, nil, bindStubClock{}, "test")
	svc.SetGestureObserver(rule)
	arrive := func(sessionID int64) {
		t.Helper()
		if err := svc.enterInvitedThreads(context.Background(), 2, sessionID, time.Time{}); err != nil {
			t.Fatalf("session %d arrives: %v", sessionID, err)
		}
	}
	arrive(50)
	arrive(51)
	if !slices.Equal(store.kept, []int64{9}) || len(store.told) != 1 || rule.stops != 1 {
		t.Fatalf("kept out of %v, %d lines, %d observations, want thread 9 and one of each", store.kept, len(store.told), rule.stops)
	}
	for _, said := range []string{"writer@host#ccccc", "thread 9", "does not foresee", "still waits", "asks for an agreement"} {
		if !strings.Contains(store.told[0], said) {
			t.Errorf("the line %q does not say %q", store.told[0], said)
		}
	}
	arrive(52)
	if len(store.kept) != 0 || len(store.told) != 1 {
		t.Errorf("the right session is kept out of %v, %d lines", store.kept, len(store.told))
	}
	if by := rule.asked[0].By; by != (domain.RecordedActor{Agent: 1, Session: 40}) {
		t.Errorf("the rule judges the invitation of %+v", by)
	}
}
