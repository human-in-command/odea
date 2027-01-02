package domain

import (
	"slices"
	"testing"
	"time"
)

var attentionNow = time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)

func ago(span time.Duration) time.Time { return attentionNow.Add(-span) }

func attentionFacts() AttentionFacts {
	reinforceAt := 1
	return AttentionFacts{
		Crew: Crew{ID: 4, StructureID: 9, Version: 2, CreatedAt: ago(30 * 24 * time.Hour)},
		Plan: StructurePlan{
			Seats: []Seat{
				{Key: "lead", HeldBy: PlanCount{AtMost: 1}, AnswerWithin: PlanDuration(2 * time.Hour)},
				{Key: "billing", Above: "lead", HeldBy: PlanCount{AtMost: 2}, ReinforceAt: &reinforceAt, AnswerWithin: PlanDuration(time.Hour)},
			},
			Threads: []PlanThread{{Key: "daily", Participants: []PlanParticipant{
				{Party: PlanPartyOwner}, {Party: PlanPartySeat, Seat: "lead"},
			}}},
		},
		Holds: []SeatHold{{Seat: "lead"}, {Seat: "billing"}},
		Work: CrewWork{Situation: CrewSituation{Sessions: []CrewSession{
			{Lineage: 1, Seat: "lead", CanAnswer: true}, {Lineage: 2, Seat: "billing", CanAnswer: true},
		}}},
	}
}

func kindsOf(found []Attention) []AttentionKind {
	var kinds []AttentionKind
	for _, attention := range found {
		kinds = append(kinds, attention.Kind)
	}
	return kinds
}

func TestNothingIsShownWhenAllIsWell(t *testing.T) {
	facts := attentionFacts()
	facts.Requests = []AttentionRequest{{MessageID: 1, Seat: "billing", At: ago(time.Minute)}}
	facts.Threads = []AttentionThread{{ID: 12, Key: "daily", Listeners: []AttentionListener{{Party: PlanPartySeat, Seat: "lead", At: ago(time.Hour)}}}}
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Errorf("attention = %+v", found)
	}
}

func TestAnEmptySeatIsShownOnlyWhenItIsMissed(t *testing.T) {
	facts := attentionFacts()
	facts.Holds = []SeatHold{{Seat: "lead"}}
	found := facts.Attention(attentionNow)
	if len(found) != 1 || found[0].Kind != AttentionSeatEmpty || found[0].NextStep != AttentionPlaceSession || found[0].Seat != "billing" || found[0].Since != facts.Crew.CreatedAt {
		t.Fatalf("never held seat: %+v", found)
	}
	asked := ago(time.Minute)
	facts.Agreements = []CrewAgreement{{ID: 7, State: CrewAgreementPending, CreatedAt: asked,
		NeededAgreement: NeededAgreement{Approver: CrewMember{Party: PlanPartySeat, Seat: "billing"}}}}
	found = facts.Attention(attentionNow)
	if len(found) != 1 || found[0].NextStep != AttentionPlaceSession || found[0].Since != asked || found[0].CrewID != 4 {
		t.Fatalf("an agreement waits: %+v", found)
	}
	left := ago(3 * time.Hour)
	facts.Agreements = nil
	facts.Holds = []SeatHold{{Seat: "lead"}, {Seat: "billing", EndedAt: &left, End: SeatHoldEndedByItself}}
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].Since != left {
		t.Fatalf("its holder left: %+v", found)
	}
	facts.Plan.Seats[1].SessionsEnd = SeatSessionEndsWhenDelivered
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Errorf("a seat that ends when delivered after normal completion: %+v", found)
	}
	facts.Holds = []SeatHold{{Seat: "lead"}, {Seat: "billing", EndedAt: &left, End: SeatHoldLaunchFailed}}
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].Kind != AttentionSeatEmpty || found[0].Seat != "billing" || found[0].Since != left {
		t.Errorf("when_delivered seat with launch_failed: %+v", found)
	}
	facts.Holds = nil
	if found := facts.Attention(attentionNow); len(found) != 2 || found[0].Kind != AttentionSeatEmpty || found[1].Kind != AttentionSeatEmpty {
		t.Errorf("fully empty crew: %+v", found)
	}
	facts.Crew.RemovedAt = &left
	facts.Plan.Seats[1].SessionsEnd = ""
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Errorf("a removed crew: %+v", found)
	}
}

func TestASeatIsOverloadedPastItsThreshold(t *testing.T) {
	facts := attentionFacts()
	facts.Requests = []AttentionRequest{
		{MessageID: 2, Seat: "billing", At: ago(time.Minute)}, {MessageID: 1, Seat: "billing", At: ago(10 * time.Minute)},
	}
	found := facts.Attention(attentionNow)
	if len(found) != 1 || found[0].NextStep != AttentionLaunchSession || found[0].Since != ago(time.Minute) || found[0].Count != 2 {
		t.Fatalf("attention = %+v", found)
	}
	facts.Holds = append(facts.Holds, SeatHold{Seat: "billing"})
	facts.Requests = append(facts.Requests, AttentionRequest{MessageID: 3, Seat: "billing", At: attentionNow})
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].NextStep != AttentionChangeStructure {
		t.Errorf("a full seat: %+v", found)
	}
}

func TestNoLaunchIsOfferedWhenTheSeatAboveIsFull(t *testing.T) {
	facts := attentionFacts()
	under := 2
	facts.Plan.Seats[0].SessionsUnder = &under
	facts.Requests = []AttentionRequest{{MessageID: 1, Seat: "billing", At: ago(2 * time.Minute)}, {MessageID: 2, Seat: "billing", At: ago(time.Minute)}}
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].NextStep != AttentionLaunchSession {
		t.Fatalf("one under the lead: %+v", found)
	}
	facts.Work.Situation.Sessions = append(facts.Work.Situation.Sessions, CrewSession{Lineage: 3, Under: "lead"})
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].NextStep != AttentionChangeStructure {
		t.Errorf("the lead has all it may have: %+v", found)
	}
}

func TestALateAnswerCountsFromItsDueDate(t *testing.T) {
	facts := attentionFacts()
	started, eta := ago(3*time.Hour), 240
	facts.Requests = []AttentionRequest{
		{MessageID: 1, ThreadID: 12, Seat: "billing", At: ago(90 * time.Minute)},
		{MessageID: 2, Seat: "lead", At: ago(5 * time.Hour), StartedAt: &started, ETAMinutes: &eta},
	}
	facts.Agreements = []CrewAgreement{
		{ID: 7, State: CrewAgreementPending, CreatedAt: ago(3 * time.Hour), NeededAgreement: NeededAgreement{Approver: CrewMember{Party: PlanPartySeat, Seat: "lead"}}},
		{ID: 8, State: CrewAgreementPending, CreatedAt: ago(time.Hour), NeededAgreement: NeededAgreement{Approver: CrewMember{Party: PlanPartySeat, Seat: "lead"}}},
	}
	found := facts.Attention(attentionNow)
	if !slices.Equal(kindsOf(found), []AttentionKind{AttentionAgreementLate, AttentionRequestLate}) {
		t.Fatalf("attention = %+v", found)
	}
	if found[0].AgreementID != 7 || found[0].Since != ago(time.Hour) || found[1].MessageID != 1 || found[1].Since != ago(30*time.Minute) {
		t.Errorf("attention = %+v", found)
	}
	facts.Work.Situation.Sessions[0].CanAnswer = false
	if found := facts.Attention(attentionNow); !slices.Equal(kindsOf(found), []AttentionKind{AttentionRequestLate}) {
		t.Errorf("an agreement that went up to the owner: %+v", found)
	}
}

func TestARepeatedGestureIsCountedOverAWeekAndOneVersion(t *testing.T) {
	facts := attentionFacts()
	refused := func(at time.Time, version int, verdict StructureVerdict) StructureObservation {
		return StructureObservation{StructureID: 9, Version: version, Verdict: verdict, Gesture: StructureGestureOpenThread,
			Ground: onSeat(SeatConstraintOpensThreads), AuthorSeat: "billing", At: at}
	}
	elsewhere := refused(ago(time.Hour), 2, StructureVerdictNo)
	elsewhere.StructureID = 8
	otherRule := refused(ago(time.Hour), 2, StructureVerdictNo)
	otherRule.Ground = onSeat(SeatConstraintPlace)
	facts.Observations = []StructureObservation{
		refused(ago(time.Hour), 2, StructureVerdictNo), refused(ago(48*time.Hour), 2, StructureVerdictAgreement),
		refused(ago(8*24*time.Hour), 2, StructureVerdictNo), refused(ago(time.Hour), 1, StructureVerdictNo),
		refused(ago(time.Hour), 2, StructureVerdictYes), elsewhere, otherRule,
	}
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Fatalf("twice: %+v", found)
	}
	facts.Observations = append(facts.Observations, refused(ago(2*time.Hour), 2, StructureVerdictNo))
	found := facts.Attention(attentionNow)
	if len(found) != 1 || found[0].Count != 3 || found[0].Since != ago(48*time.Hour) || found[0].Gesture != StructureGestureOpenThread ||
		found[0].Constraint != "opens_threads" {
		t.Errorf("attention = %+v", found)
	}
}

func TestAStandingThreadIsCrowdedByWhatThePlanDoesNotForesee(t *testing.T) {
	facts := attentionFacts()
	facts.Threads = []AttentionThread{{ID: 12, Key: "daily", Listeners: []AttentionListener{
		{Party: PlanPartySeat, Seat: "lead", At: ago(time.Minute)}, {Party: PlanPartySeat, Seat: "lead", At: ago(time.Hour)},
		{Party: PlanPartyOwnerAgents, At: ago(30 * time.Minute)}, {Party: PlanPartyOwner, At: ago(2 * time.Hour)},
	}}}
	found := facts.Attention(attentionNow)
	if len(found) != 1 || found[0].Since != ago(30*time.Minute) || found[0].Count != 3 || found[0].ThreadID != 12 {
		t.Fatalf("attention = %+v", found)
	}
	facts.Plan.Threads[0].Participants = append(facts.Plan.Threads[0].Participants, PlanParticipant{Party: PlanPartyOwnerAgents})
	facts.Plan.Seats[0].HeldBy = PlanCount{Unlimited: true}
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Errorf("all foreseen: %+v", found)
	}
}

func TestASessionSeesItsSeatAndThoseUnderIt(t *testing.T) {
	plan := attentionFacts().Plan
	found := []Attention{
		{Kind: AttentionSeatEmpty, Seat: "billing"}, {Kind: AttentionRequestLate, Seat: "lead"},
		{Kind: AttentionGestureRepeated, Seat: "billing"}, {Kind: AttentionThreadCrowded},
	}
	for seat, want := range map[SeatKey]int{"lead": 2, "billing": 1, "": 0} {
		if seen := plan.AttentionSeenFrom(seat, found); len(seen) != want {
			t.Errorf("%q sees %+v", seat, seen)
		}
	}
}

func TestWhoWasThereBeforeTheLinkDoesNotCrowdTheThread(t *testing.T) {
	early, late := ago(2*time.Hour), ago(time.Minute)
	facts := attentionFacts()
	facts.Threads = []AttentionThread{{ID: 12, Key: "daily", Listeners: []AttentionListener{
		{Party: PlanPartyOwnerAgents, At: early, WasThereBefore: true}, {Party: PlanPartyOutside, At: early, WasThereBefore: true},
		{Party: PlanPartySeat, Seat: "lead", At: early, WasThereBefore: true}, {Party: PlanPartySeat, Seat: "lead", At: early.Add(time.Minute), WasThereBefore: true},
	}}}
	if found := facts.Attention(attentionNow); len(found) != 0 {
		t.Errorf("those who were there crowd the thread: %+v", found)
	}
	facts.Threads[0].Listeners = append(facts.Threads[0].Listeners, AttentionListener{Party: PlanPartyOwnerAgents, At: late})
	if found := facts.Attention(attentionNow); len(found) != 1 || found[0].Kind != AttentionThreadCrowded || found[0].Since != late {
		t.Errorf("somebody who came since: %+v", found)
	}
}
