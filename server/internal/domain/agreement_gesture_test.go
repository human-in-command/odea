package domain

import (
	"slices"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestTheContractListsEveryGestureThatCanWaitForAnAgreement(t *testing.T) {
	never := []StructureGestureKind{StructureGestureQuestionOwner, StructureGestureChangeLevel, StructureGestureReply, StructureGestureAlertAbove}
	for _, kind := range AllStructureGestureKinds() {
		if listed := apiv3.StructureGestureKind(kind).Valid(); listed == slices.Contains(never, kind) {
			t.Errorf("the gesture %s is in the contract: %v", kind, listed)
		}
	}
	if listed := apiv3.AllStructureGestureKinds(); len(listed)+len(never) != len(AllStructureGestureKinds()) {
		t.Errorf("%d gestures in the contract, %d that never wait", len(listed), len(never))
	}
}

func TestASignalSidewaysWaitsAsAWakeUp(t *testing.T) {
	work := observedCrewWork()
	work.Mode = CrewBlocks
	right := rightActor
	right.Address, right.Account = "reviewer@host#ab12", work.Situation.Owner
	asked := AskedGesture{Kind: StructureGestureAlertAbove, Thread: 9, By: lowActor.Asked, Targets: []RecordedActor{right.Asked}}
	around := GestureSurroundings{Asked: []GestureActor{lowActor, right}, Present: []GestureActor{lowActor}, Opener: lowActor}
	stopped := work.Settle(asked, around)
	if stopped == nil || stopped.Needed == nil || stopped.Needed.Gesture != StructureGestureWake || !slices.Equal(stopped.Needed.Targets, []AgreementTarget{{Asked: right.Asked, Address: right.Address}}) {
		t.Fatalf("stopped = %+v", stopped)
	}
	if !apiv3.StructureGestureKind(stopped.Needed.Gesture).Valid() {
		t.Errorf("%s is not in the contract", stopped.Needed.Gesture)
	}
}

func TestAnAgreementNamesWhatItIsGivenFor(t *testing.T) {
	for _, tc := range []struct {
		gesture  StructureGestureKind
		kept     KeptGesture
		isReader bool
		want     string
	}{
		{StructureGestureEnterThread, KeptGesture{Call: KeptCallInviteParticipant, Targets: []string{"a@m#1"}}, false, "bring a@m#1 into thread 7"},
		{StructureGestureEnterThread, KeptGesture{Call: KeptCallJoinThread}, false, "enter thread 7"},
		{StructureGestureLeaveThread, KeptGesture{Call: KeptCallRemoveParticipant, Targets: []string{"a@m#1"}}, false, "remove a@m#1 from thread 7"},
		{StructureGestureWake, KeptGesture{Call: KeptCallPostRequest, Targets: []string{"a@m#1", "b@m#2"}}, false, "wake a@m#1, b@m#2 in thread 7"},
		{StructureGestureWake, KeptGesture{Call: KeptCallCreateWakeup}, false, "wake everyone in thread 7"},
		{StructureGestureOpenThread, KeptGesture{Call: KeptCallCreateThread, Targets: []string{"a@m#1"}}, false, "open a thread with a@m#1"},
		{StructureGestureRenameThread, KeptGesture{Call: KeptCallRenameThread, NewName: "Autumn"}, true, `rename thread 7 to "Autumn"`},
		{StructureGestureRenameThread, KeptGesture{Call: KeptCallRenameThread, NewName: "Autumn"}, false, "rename thread 7"},
		{StructureGestureRenameThread, KeptGesture{Call: KeptCallSetThreadGoal, NewGoal: "Ship"}, true, `change the goal of thread 7 to "Ship"`},
		{StructureGestureRenameThread, KeptGesture{Call: KeptCallSetThreadGoal}, true, "clear the goal of thread 7"},
		{StructureGestureLaunchSession, KeptGesture{Call: KeptCallLaunchSession}, false, "launch a session in thread 7"},
		{StructureGestureRenameThread, KeptGesture{Call: KeptCallSetThreadGoal, NewGoal: "Ship"}, false, "change the goal of thread 7"},
	} {
		tc.kept.Input = []byte(`{}`)
		request, err := tc.kept.Stored()
		if err != nil {
			t.Fatal(err)
		}
		agreement := CrewAgreement{NeededAgreement: NeededAgreement{Gesture: tc.gesture, Thread: 7}, Request: request}
		if got := agreement.Act(tc.isReader); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.kept.Call, got, tc.want)
		}
	}
}

func TestTheSignalSaysWhenTheOneWhoAsksHasNoSeat(t *testing.T) {
	line := CrewAgreement{ID: 3, NeededAgreement: NeededAgreement{Gesture: StructureGestureCloseThread, Thread: 7}}.AskLine("a@m#1", "", false)
	if !strings.Contains(line, "a@m#1, without a seat, wants to close thread 7") {
		t.Errorf("the signal says %q", line)
	}
}

func TestALaunchWithoutAThreadOpensOne(t *testing.T) {
	launch := CrewAgreement{NeededAgreement: NeededAgreement{Gesture: StructureGestureLaunchSession}, Request: `{"call":"launch_session","input":{}}`}
	if got := launch.Act(false); got != "launch a session in a new thread" {
		t.Errorf("the launch says %q", got)
	}
}

func TestATargetOfAnotherAccountKeepsNoAddress(t *testing.T) {
	const owner, other = 1, 2
	seated := GestureActor{Asked: RecordedActor{Agent: 80, Session: 800}, Account: owner}
	foreign := GestureActor{Asked: RecordedActor{Agent: 81, Session: 810}, Account: other}
	person := GestureActor{Asked: RecordedActor{Agent: 82}, Account: other, IsPerson: true}
	guest := GestureActor{Asked: RecordedActor{Agent: 83}, Account: other, IsGuest: true}
	unknown := GestureActor{Asked: RecordedActor{Agent: 84}}
	seated.Address = GestureAddress(seated, "reviewer", "host", "ab12", "")
	foreign.Address = GestureAddress(foreign, "writer", "laptop", "cd34", "")
	person.Address = GestureAddress(person, "Alice", "host", "", "alice")
	guest.Address = GestureAddress(guest, "visitor", "gateway", "", "")
	around := GestureSurroundings{Asked: []GestureActor{seated, foreign, person, guest, unknown}}
	asked := AskedGesture{Kind: StructureGestureLeaveThread, Thread: 9}
	for _, actor := range around.Asked {
		asked.Targets = append(asked.Targets, actor.Asked)
	}
	want := []AgreementTarget{
		{Asked: seated.Asked, Address: "reviewer@host#ab12"},
		{Asked: foreign.Asked, IsForeign: true},
		{Asked: person.Asked, Address: "alice@" + HumanAddressSuffix},
		{Asked: guest.Asked, Address: "visitor@gateway"},
	}
	if got := around.targetsOf(asked, owner, StructurePlan{}); !slices.Equal(got, want) {
		t.Errorf("targets = %+v, want %+v", got, want)
	}
	if alone := GestureAddress(GestureActor{IsGuest: true}, "visitor", "", "", ""); alone != "" {
		t.Errorf("a name alone is given as an address: %q", alone)
	}
}

func TestAnAgentOfAnotherAccountNeverAsksAnAgreement(t *testing.T) {
	work := observedCrewWork()
	work.Mode = CrewBlocks
	foreign := GestureActor{Asked: RecordedActor{Agent: 81, Session: 810}, Session: 810, Account: work.Situation.Owner + 1, Lineage: 810}
	around := GestureSurroundings{Asked: []GestureActor{foreign, lowActor}, Present: []GestureActor{lowActor, foreign}, Opener: lowActor}
	for _, kind := range AllStructureGestureKinds() {
		asked := AskedGesture{Kind: kind, Thread: 9, By: foreign.Asked, Targets: []RecordedActor{lowActor.Asked}}
		if stopped := work.Settle(asked, around); stopped != nil && stopped.Needed != nil {
			t.Errorf("%s: an agent of another account asks %+v", kind, stopped.Needed)
		}
	}
}

func TestSeatWakeupAgreementNamesSeatsNotEveryone(t *testing.T) {
	work := observedCrewWork()
	work.Mode = CrewBlocks
	work.Situation.Plan.Seats = append(work.Situation.Plan.Seats, Seat{Key: "billing", Name: "Billing desk"})
	asked := AskedGesture{
		Kind:        StructureGestureWake,
		Thread:      9,
		By:          lowActor.Asked,
		TargetSeats: []SeatKey{"billing"},
	}
	around := GestureSurroundings{
		Asked:   []GestureActor{lowActor},
		Present: []GestureActor{lowActor},
		Opener:  lowActor,
		Origin:  CrewThreadOrigin{ThreadID: 9, CrewID: work.CrewID, Kind: StructureObjectThread, Key: "daily", IsKept: true},
	}
	stopped := work.Settle(asked, around)
	if stopped == nil || stopped.Needed == nil {
		t.Fatalf("stopped = %+v, want NeededAgreement", stopped)
	}
	wantTargets := []AgreementTarget{{Address: `seat "Billing desk"`}}
	if !slices.Equal(stopped.Needed.Targets, wantTargets) {
		t.Fatalf("targets = %+v, want %+v", stopped.Needed.Targets, wantTargets)
	}
	kept := KeptGesture{Call: KeptCallCreateWakeup, Targets: []string{stopped.Needed.Targets[0].Address}, Input: []byte(`{}`)}
	request, err := kept.Stored()
	if err != nil {
		t.Fatal(err)
	}
	agreement := CrewAgreement{ID: 4, NeededAgreement: *stopped.Needed, Request: request}
	act := agreement.Act(false)
	if act != `wake seat "Billing desk" in thread 9` {
		t.Fatalf("Act = %q, want seat name", act)
	}
	ask := agreement.AskLine("a@m#1", "", false)
	if strings.Contains(ask, "everyone") || !strings.Contains(ask, `wants to wake seat "Billing desk" in thread 9`) {
		t.Fatalf("AskLine = %q, must name seat and never everyone", ask)
	}
}
