package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testattach"
)

func openingFixture(targetCreator int64, creatorInOrigin bool) *testattach.Fixture {
	owner := int64(7)
	f := &testattach.Fixture{
		DeckID: 500,
		Deck: contentports.DeckPolicyInfo{
			DeckID: 500,
			Title:  "Spec",
			OriginThread: domain.ThreadDeckPolicy{
				ID: 1, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
				Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 99,
			},
		},
		Threads: map[int64]domain.ThreadDeckPolicy{
			100: {
				ID: 100, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
				Access: domain.ThreadAccessInvitation, OwnerUserID: &owner, CreatedBy: targetCreator,
			},
		},
		Members: map[int64]map[int64]bool{},
	}
	if creatorInOrigin {
		f.Members[1] = map[int64]bool{11: true}
	}
	return f
}

func attachIntoOpening(t *testing.T, f *testattach.Fixture, opening bool) error {
	t.Helper()
	svc := NewService(nil, Stores{
		DeckThreadPolicies: f.Policies(),
		Threads:            f.ThreadScope(),
		DeckThreadWrites:   f.Writes(),
		ThreadMessages:     f.Messages(),
	}, nil, ports.NewFakeClock(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 11, SessionID: 42, AgentName: "creator", MachineName: "m"}
	_, err := svc.AttachDeckInTx(context.Background(), actor, 100, 500, AttachDeckOptions{
		OpeningForOthers: opening,
	})
	return err
}

func TestAttachDeckInTxOpeningAcceptsTheCreatorOfTheTarget(t *testing.T) {
	t.Parallel()
	f := openingFixture(11, true)
	if err := attachIntoOpening(t, f, true); err != nil {
		t.Fatalf("attach in the opening refused: %v", err)
	}
	if len(f.Links) != 1 || f.Links[0].ThreadID != 100 || f.Links[0].DeckID != 500 {
		t.Fatalf("links = %+v, want one attachment of deck 500 into thread 100", f.Links)
	}
}

func TestAttachDeckInTxOpeningRefusesAnotherCreator(t *testing.T) {
	t.Parallel()
	f := openingFixture(12, true)
	err := attachIntoOpening(t, f, true)
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("err = %v, want a refusal: the flag is for the creator of the target only", err)
	}
	if len(f.Links) != 0 {
		t.Fatalf("links written by a refused attach: %+v", f.Links)
	}
}

func TestAttachDeckInTxWithoutOpeningFlagRefusesANonParticipant(t *testing.T) {
	t.Parallel()
	f := openingFixture(11, true)
	err := attachIntoOpening(t, f, false)
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("err = %v, want a refusal: the creator is not in the target without the flag", err)
	}
	if len(f.Links) != 0 {
		t.Fatalf("links written by a refused attach: %+v", f.Links)
	}
}

func TestAttachDeckInTxOpeningKeepsTheOriginRights(t *testing.T) {
	t.Parallel()
	f := openingFixture(11, false)
	err := attachIntoOpening(t, f, true)
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("err = %v, want a refusal: the creator is not in the origin of the document", err)
	}
	if len(f.Links) != 0 {
		t.Fatalf("links written by a refused attach: %+v", f.Links)
	}
}
