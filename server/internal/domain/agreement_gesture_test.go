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
	right.Address = "reviewer@host#ab12"
	asked := AskedGesture{Kind: StructureGestureAlertAbove, Thread: 9, By: lowActor.Asked, Targets: []RecordedActor{right.Asked}}
	around := GestureSurroundings{Asked: []GestureActor{lowActor, right}, Present: []GestureActor{lowActor}, Opener: lowActor}
	stopped := work.Settle(asked, around)
	if stopped == nil || stopped.Needed == nil || stopped.Needed.Gesture != StructureGestureWake || !slices.Equal(stopped.Needed.Targets, []string{right.Address}) {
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

func TestTheTargetsOfAnAgreementAreAddressesOnly(t *testing.T) {
	seated, guest, person, unknown := rightActor, GestureActor{Asked: RecordedActor{Agent: 81}, IsGuest: true}, GestureActor{Asked: RecordedActor{Agent: 82}, IsPerson: true}, GestureActor{Asked: RecordedActor{Agent: 83}}
	seated.Address = GestureAddress(seated, "reviewer", "host", "ab12", "")
	guest.Address = GestureAddress(guest, "visitor", "gateway", "", "")
	person.Address = GestureAddress(person, "Alice", "host", "", "alice")
	unknown.Address = GestureAddress(unknown, "", "", "", "")
	around := GestureSurroundings{Asked: []GestureActor{lowActor, seated, guest, person, unknown}, Present: []GestureActor{lowActor}, Opener: lowActor}
	asked := AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: lowActor.Asked}
	for _, actor := range around.Asked {
		asked.Targets = append(asked.Targets, actor.Asked)
	}
	want := []string{"reviewer@host#ab12", "visitor@gateway", "alice@" + HumanAddressSuffix}
	if got := around.addressesOf(asked); !slices.Equal(got, want) {
		t.Errorf("targets = %q, want %q", got, want)
	}
	if withoutMachine := GestureAddress(GestureActor{IsGuest: true}, "visitor", "", "", ""); withoutMachine != "" {
		t.Errorf("a name alone is given as an address: %q", withoutMachine)
	}
}
