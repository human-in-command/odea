package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

const linkedThreadID int64 = 30

func linkPlan() StructurePlan {
	return StructurePlan{
		Seats: []Seat{{Key: "desk", Name: "Front desk"}, {Key: "night", Name: "Night desk"}},
		Threads: []PlanThread{{Key: "daily", Participants: []PlanParticipant{
			{Party: PlanPartyOwner, Entry: PlanParticipantPresent},
			{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent},
			{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantMayEnter},
			{Party: PlanPartyOwnerAgents, Entry: PlanParticipantMayEnter},
		}}},
	}
}

func threadOfOwner() ThreadToLink {
	owner := ownerAccount
	return ThreadToLink{
		Thread:      Thread{ID: linkedThreadID, Subject: "Orders", State: ThreadStateOpen, Scope: ThreadScopePersonal, Access: ThreadAccessFree, OwnerUserID: &owner},
		Invitations: 2,
	}
}

func linkCard(plan StructurePlan) ThreadLinkCard {
	seated := func(lineage int64, seat SeatKey) GestureActor {
		return GestureActor{Asked: askedOf(lineage), Session: lineage, Account: ownerAccount, Lineage: lineage, Hold: SeatHold{CrewID: observedCrew, Seat: seat}}
	}
	return threadOfOwner().CardFor(Crew{ID: observedCrew, StructureID: 4, Version: 2}, plan, "daily", []ThreadLinkPerson{
		{Handle: "web@laptop#aaaaa", Actor: seated(1, "desk")},
		{Handle: "web@laptop#bbbbb", Actor: seated(2, "billing")},
		{ParticipantID: 11, Handle: "@alice", Actor: ownerActor},
		{ParticipantID: 12, Handle: "web@laptop#ccccc", Actor: seated(3, "night")},
		{ParticipantID: 13, Handle: "Visitor", Actor: guestActor},
		{ParticipantID: 14, Handle: "web@laptop#ddddd", Actor: seated(4, "billing")},
		{ParticipantID: 15, Handle: "web@laptop#eeeee", Actor: seated(5, "night"), ReadsFrom: 40},
	})
}

func TestTheCardNamesWhoWillReadThePastAndWhoIsThere(t *testing.T) {
	card := linkCard(linkPlan())
	type line struct {
		reader   ThreadReader
		name     string
		sessions string
	}
	got := make([]line, 0, len(card.Readers))
	for _, reader := range card.Readers {
		got = append(got, line{reader.ThreadReader, reader.SeatName, strings.Join(reader.Sessions, " ")})
	}
	want := []line{
		{ThreadReader{PlanPartySeat, "desk"}, "Front desk", "web@laptop#aaaaa"},
		{ThreadReader{PlanPartySeat, "night"}, "Night desk", "web@laptop#eeeee"},
		{ThreadReader{PlanPartyOwnerAgents, ""}, "", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("readers = %+v, want %+v", got, want)
	}
	there := []ThreadLinkParticipant{
		{11, "@alice", PlanPartyOwner, true},
		{12, "web@laptop#ccccc", PlanPartySeat, true},
		{13, "Visitor", PlanPartyOutside, false},
		{14, "web@laptop#ddddd", PlanPartySeat, false},
		{15, "web@laptop#eeeee", PlanPartySeat, true},
	}
	if !slices.Equal(card.Participants, there) {
		t.Errorf("participants = %+v, want %+v", card.Participants, there)
	}
	if card.LostInvitations != 2 {
		t.Errorf("%d invitations are lost, want 2", card.LostInvitations)
	}
	open := linkPlan()
	open.Threads[0].Participants = append(open.Threads[0].Participants, PlanParticipant{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter})
	if card := linkCard(open); card.LostInvitations != 0 || len(card.Readers) != 4 {
		t.Errorf("a plan open to the outside: %d lost, readers %+v", card.LostInvitations, card.Readers)
	}
}

func TestOnlyTheListTheOwnerSawIsApproved(t *testing.T) {
	card := linkCard(linkPlan())
	approved := ThreadLinkApproval{ThreadID: linkedThreadID, StructureID: 4, Version: 2, Readers: card.PastReaders(), Participants: []int64{15, 14, 13, 12, 11}, LostInvitations: 2}
	if refusal := card.CheckApproval(approved); refusal != nil {
		t.Errorf("the list as shown, in another order: %v", refusal)
	}
	for name, change := range map[string]func(*ThreadLinkApproval){
		"nothing approved": func(approval *ThreadLinkApproval) { approval.Readers = nil },
		"a reader less":    func(approval *ThreadLinkApproval) { approval.Readers = approval.Readers[1:] },
		"a reader more": func(approval *ThreadLinkApproval) {
			approval.Readers = append(approval.Readers, ThreadReader{Party: PlanPartyOutside})
		},
		"another seat":         func(approval *ThreadLinkApproval) { approval.Readers[0].Seat = "billing" },
		"a participant less":   func(approval *ThreadLinkApproval) { approval.Participants = approval.Participants[1:] },
		"another version":      func(approval *ThreadLinkApproval) { approval.Version = 1 },
		"another structure":    func(approval *ThreadLinkApproval) { approval.StructureID = 5 },
		"a participant before": func(approval *ThreadLinkApproval) { approval.Participants = append(approval.Participants, 16) },
		"an invitation since":  func(approval *ThreadLinkApproval) { approval.LostInvitations = 1 },
	} {
		stale := approved
		stale.Readers, stale.Participants = slices.Clone(approved.Readers), slices.Clone(approved.Participants)
		change(&stale)
		refusal := card.CheckApproval(stale)
		if refusal == nil || refusal.Code != apiv3.CodeConfirmationRequired {
			t.Errorf("%s: %v, want a new confirmation", name, refusal)
			continue
		}
		for _, part := range []string{`seat "Front desk"`, `seat "Night desk"`, "an agent of the owner without a seat", "next agents"} {
			if !strings.Contains(refusal.Why, part) {
				t.Errorf("%s: %q does not say %q", name, refusal.Why, part)
			}
		}
	}
}

func TestAThreadThatCannotBeLinkedSaysWhy(t *testing.T) {
	now, stranger := time.Now(), ownerAccount+1
	for name, tc := range map[string]struct {
		change func(*ThreadToLink)
		code   apiv3.RefusalCode
	}{
		"an open thread of the owner": {func(*ThreadToLink) {}, ""},
		"a thread of someone else":    {func(found *ThreadToLink) { found.Thread.OwnerUserID = &stranger }, apiv3.CodeNotFound},
		"someone else's closed one": {func(found *ThreadToLink) {
			found.Thread.OwnerUserID, found.Thread.State, found.HasCrew = &stranger, ThreadStateClosed, true
		}, apiv3.CodeNotFound},
		"a thread without owner": {func(found *ThreadToLink) { found.Thread.OwnerUserID = nil }, apiv3.CodeNotFound},
		"a team thread":          {func(found *ThreadToLink) { found.Thread.Scope = ThreadScopeTeam }, apiv3.CodeTeamAccess},
		"a closed thread":        {func(found *ThreadToLink) { found.Thread.State = ThreadStateClosed }, apiv3.CodeThreadClosed},
		"an archived thread":     {func(found *ThreadToLink) { found.Thread.ArchivedAt = &now }, apiv3.CodeThreadArchived},
		"a thread of a crew":     {func(found *ThreadToLink) { found.HasCrew = true }, apiv3.CodeAlreadyTaken},
	} {
		found := threadOfOwner()
		tc.change(&found)
		refusal := found.Check(ownerAccount)
		if (tc.code == "") != (refusal == nil) || (refusal != nil && refusal.Code != tc.code) {
			t.Errorf("%s: %v, want %q", name, refusal, tc.code)
		}
	}
	for name, actor := range map[string]Actor{
		"a session of the owner": {Kind: ActorSession, UserID: ownerAccount, SessionID: 5},
		"a machine":              {Kind: ActorMachine, UserID: ownerAccount},
		"a guest":                {Kind: ActorGateway, UserID: ownerAccount},
		"nobody":                 {Kind: ActorOperator},
	} {
		if refusal := CheckThreadLinkedByOwner(actor); refusal == nil || refusal.Code != apiv3.CodeAccessDenied {
			t.Errorf("%s links a thread: %v", name, refusal)
		}
	}
}

func TestAnApprovalOpensThePastToWhoItNamesOnly(t *testing.T) {
	desk, night := ThreadReader{Party: PlanPartySeat, Seat: "desk"}, ThreadReader{Party: PlanPartySeat, Seat: "night"}
	agents := ThreadReader{Party: PlanPartyOwnerAgents}
	linked := ThreadApproval{IsLinked: true, Readers: []ThreadReader{desk}}
	for name, tc := range map[string]struct {
		approval ThreadApproval
		reader   ThreadReader
		want     int64
	}{
		"a thread of the structure": {ThreadApproval{}, night, 0},
		"an approved seat":          {linked, desk, 0},
		"a seat added later":        {linked, night, 91},
		"another agent":             {linked, agents, 91},
		"nobody approved":           {ThreadApproval{IsLinked: true}, desk, 91},
	} {
		if got := tc.approval.ReadsFrom(tc.reader, 91); got != tc.want {
			t.Errorf("%s reads from %d, want %d", name, got, tc.want)
		}
	}
	entry := PlanThreadEntry{OwnerUserID: ownerAccount, Plan: linkPlan(), Kind: StructureObjectThread, Key: "daily", Approval: linked}
	session := Actor{Kind: ActorSession, UserID: ownerAccount, SessionID: 5}
	for seat, want := range map[SeatKey]bool{"desk": true, "night": false, "": false} {
		entry.HeldSeat = seat
		if got := entry.LetsIn(session); got != want {
			t.Errorf("seat %q enters by itself: %v, want %v", seat, got, want)
		}
	}
}

func TestAnApprovalEndsWithTheStructureAndTheSeat(t *testing.T) {
	origin := CrewThreadOrigin{StructureID: 4, Key: "daily"}
	if kept := linkPlan().ReadersKept(origin, 4); len(kept) != 3 {
		t.Errorf("the same plan keeps %+v", kept)
	}
	if kept := linkPlan().ReadersKept(origin, 5); len(kept) != 0 {
		t.Errorf("another structure keeps %+v", kept)
	}
	shorter := linkPlan()
	shorter.Threads[0].Participants = shorter.Threads[0].Participants[:2]
	if kept := shorter.ReadersKept(origin, 4); !slices.Equal(kept, []ThreadReader{{Party: PlanPartySeat, Seat: "desk"}}) {
		t.Errorf("a plan without the night desk keeps %+v", kept)
	}
}

func TestAnInvitationFromBeforeTheLinkStops(t *testing.T) {
	linkedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	before, after := linkedAt.Add(-time.Hour), linkedAt.Add(time.Hour)
	if refusal := (ThreadSummary{}).CheckOutsideInvitedAt(before); refusal != nil {
		t.Errorf("a thread open to the outside: %v", refusal)
	}
	stopped := ThreadSummary{OutsideStoppedAt: &linkedAt}
	if refusal := stopped.CheckOutsideInvitedAt(before); refusal == nil || refusal.Code != apiv3.CodeOutOfScope {
		t.Errorf("an invitation from before: %v", refusal)
	}
	if refusal := stopped.CheckOutsideInvitedAt(after); refusal != nil {
		t.Errorf("an invitation from after: %v", refusal)
	}
}

func TestALinkedThreadNeverSaysTheStructureCreatedIt(t *testing.T) {
	linkedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	reading := StructureOriginReading{
		Origin:   StructureOrigin{CrewID: 3, StructureID: 2, Version: 5, Kind: StructureObjectThread, Key: "daily"},
		Audience: CrewAudience{OwnerUserID: 1}, LinkedAt: &linkedAt,
	}
	shown := OriginsShownTo([]StructureOriginReading{reading}, Actor{Kind: ActorOperator, UserID: 1})
	want := apiv3.StructureLink{CrewID: 3, StructureID: 2, Version: 5, Key: "daily", LinkedAt: linkedAt}
	if shown.Thread != nil || shown.Link == nil || *shown.Link.Shown() != want {
		t.Errorf("the owner reads %+v and %+v", shown.Thread, shown.Link)
	}
	if shown := OriginsShownTo([]StructureOriginReading{reading}, Actor{Kind: ActorSession, UserID: 1, SessionID: 5}); shown.Link != nil {
		t.Errorf("a session outside the crew reads %+v", shown.Link)
	}
	if (*StructureLink)(nil).Shown() != nil {
		t.Error("a thread without a link shows one")
	}
}
