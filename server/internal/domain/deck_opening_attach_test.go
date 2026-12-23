package domain

import "testing"

// TestCanAttachDeck_OpeningForOthers pins the one right of a thread opened for
// others: its creator attaches documents in the opening transaction without being
// in the thread yet. Origin rights are judged as usual, and no later attachment
// gets the right.
func TestCanAttachDeck_OpeningForOthers(t *testing.T) {
	t.Parallel()
	ownerID := int64(10)
	creator := Actor{Kind: ActorSession, UserID: ownerID, AgentID: 100, SessionID: 1000}
	freeOrigin := ThreadDeckPolicy{ID: 1, State: ThreadStateOpen, Scope: ThreadScopePersonal, Access: ThreadAccessFree, OwnerUserID: int64Ptr(ownerID), CreatedBy: 99}
	closedOrigin := ThreadDeckPolicy{ID: 2, State: ThreadStateOpen, Scope: ThreadScopePersonal, Access: ThreadAccessInvitation, OwnerUserID: int64Ptr(ownerID), CreatedBy: 99}
	// The thread being opened: created by the creator, who is not in it.
	target := ThreadDeckPolicy{ID: 10, State: ThreadStateOpen, Scope: ThreadScopePersonal, Access: ThreadAccessInvitation, OwnerUserID: int64Ptr(ownerID), CreatedBy: 100}

	opening := AttachDeckInput{
		Actor:              creator,
		OriginThread:       freeOrigin,
		TargetThread:       target,
		ActorInOriginScope: true,
		ActorInTargetScope: true,
		ActorInOrigin:      true,
		OpeningForOthers:   true,
	}
	withOrigin := func(origin ThreadDeckPolicy, edit func(*AttachDeckInput)) AttachDeckInput {
		in := opening
		in.OriginThread = origin
		if edit != nil {
			edit(&in)
		}
		return in
	}
	notInOrigin := func(in *AttachDeckInput) { in.ActorInOrigin = false }
	afterOpening := func(in *AttachDeckInput) { in.OpeningForOthers = false }
	creatorOfClosed := func(in *AttachDeckInput) { in.ActorIsOriginCreator = true }

	cases := []struct {
		name    string
		in      AttachDeckInput
		refused bool
	}{
		{
			name:    "opening for others, document from a free origin the creator is in",
			in:      opening,
			refused: false,
		},
		{
			name:    "opening for others, document from a free origin the creator is not in",
			in:      withOrigin(freeOrigin, notInOrigin),
			refused: true,
		},
		{
			name:    "opening for others, document from an invitation origin the creator is not in",
			in:      withOrigin(closedOrigin, notInOrigin),
			refused: true,
		},
		{
			name:    "opening for others, document from an invitation origin the creator created",
			in:      withOrigin(closedOrigin, func(in *AttachDeckInput) { notInOrigin(in); creatorOfClosed(in) }),
			refused: false,
		},
		{
			name:    "after the opening, the creator is not in the target: refused",
			in:      withOrigin(freeOrigin, func(in *AttachDeckInput) { afterOpening(in); in.ActorInTarget = false }),
			refused: true,
		},
		{
			name:    "a creator who is in the target attaches as before",
			in:      withOrigin(freeOrigin, func(in *AttachDeckInput) { afterOpening(in); in.ActorInTarget = true }),
			refused: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanAttachDeck(tc.in) != nil
			if got != tc.refused {
				t.Fatalf("CanAttachDeck refused=%v, want %v (refusal: %v)", got, tc.refused, CanAttachDeck(tc.in))
			}
		})
	}
}
