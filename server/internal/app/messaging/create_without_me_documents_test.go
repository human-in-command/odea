package messaging

import (
	"context"
	"testing"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testattach"
)

// TestCreateThreadWithoutMeAttachesItsDocumentsAtTheOpening: a thread opened for
// others with --doc takes the document at its opening, though the creator is not
// yet in it. The thread is the creator's own (ID 100, created by agent 11), and the
// creator is in the origin thread of the document.
func TestCreateThreadWithoutMeAttachesItsDocumentsAtTheOpening(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	svc := serviceFor(repo, now)

	owner := int64(7)
	fixture := &testattach.Fixture{
		DeckID: 500,
		Deck: contentports.DeckPolicyInfo{
			DeckID: 500,
			Title:  "Spec",
			OriginThread: domain.ThreadDeckPolicy{
				ID: 1, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
				Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 99,
			},
		},
		// The thread the creation opens gets ID 100 from the stub: its policy is the creator's.
		Threads: map[int64]domain.ThreadDeckPolicy{
			100: {ID: 100, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
				Access: domain.ThreadAccessInvitation, OwnerUserID: &owner, CreatedBy: 11},
		},
		Members: map[int64]map[int64]bool{1: {11: true}},
	}
	content := contentapp.NewService(nil, contentapp.Stores{
		DeckThreadPolicies: fixture.Policies(),
		Threads:            fixture.ThreadScope(),
		DeckThreadWrites:   fixture.Writes(),
		ThreadMessages:     fixture.Messages(),
	}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
	svc.SetContentService(content)

	actor := creatorActor()
	actor.AgentName, actor.MachineName = "creator", "m"
	if _, err := svc.CreateThread(context.Background(), actor, CreateThreadInput{
		Subject:      "Opened for others with a document",
		Participants: []string{"bob@m", "carol@m"},
		WithoutMe:    true,
		DocIDs:       []int64{500},
	}); err != nil {
		t.Fatalf("CreateThread without_me with a document: %v", err)
	}
	if len(fixture.Links) != 1 || fixture.Links[0].ThreadID != 100 || fixture.Links[0].DeckID != 500 {
		t.Fatalf("links = %+v, want deck 500 attached to thread 100 at the opening", fixture.Links)
	}
	if participantAgentIDs(repo.participants)[11] {
		t.Fatalf("the creator was entered in the thread by the attachment: %+v", repo.participants)
	}
}
