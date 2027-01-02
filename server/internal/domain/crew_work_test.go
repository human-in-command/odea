package domain

import (
	"slices"
	"testing"
)

const observedCrew int64 = 40

func askedOf(lineage int64) RecordedActor {
	return RecordedActor{Agent: 100 + lineage, Session: 200 + lineage}
}

func actorOf(lineage int64, seat, countsFor SeatKey) GestureActor {
	actor := GestureActor{Asked: askedOf(lineage), Session: 200 + lineage, Account: ownerAccount, Lineage: lineage}
	if seat != "" || countsFor != "" {
		actor.Hold = SeatHold{CrewID: observedCrew, Seat: seat, CountsFor: countsFor}
	}
	return actor
}

var (
	topActor      = actorOf(sessionTop, "top", "")
	leftActor     = actorOf(sessionLeft, "left", "")
	rightActor    = actorOf(sessionRight, "right", "")
	lowActor      = actorOf(sessionLow, "low", "")
	helperActor   = actorOf(sessionHelper, "", "left")
	strangerActor = actorOf(sessionStranger, "", "")
	ownerActor    = GestureActor{Asked: RecordedActor{Agent: 90}, Account: ownerAccount, IsPerson: true}
	guestActor    = GestureActor{Asked: RecordedActor{Agent: 91}, IsGuest: true}
)

func observedCrewWork() CrewWork {
	work := CrewWork{CrewID: observedCrew, StructureID: 4, Version: 2, Situation: workingCrew()}
	work.Situation.Threads = nil
	return work
}

type observedAnswer struct {
	gesture StructureGestureKind
	verdict StructureVerdict
	reason  StructureAnswerReason
}

func TestACrewObservesTheGesturesThatTouchIt(t *testing.T) {
	elsewhere := actorOf(50, "top", "")
	elsewhere.Hold.CrewID = 41
	everyone := []GestureActor{topActor, leftActor, rightActor, lowActor, helperActor, strangerActor, ownerActor, guestActor, elsewhere}
	yes := func(kind StructureGestureKind) observedAnswer {
		return observedAnswer{kind, StructureVerdictYes, StructureReasonForeseen}
	}
	agreement := func(kind StructureGestureKind) observedAnswer {
		return observedAnswer{kind, StructureVerdictAgreement, StructureReasonNotForeseen}
	}
	cases := []struct {
		name    string
		asked   AskedGesture
		present []GestureActor
		opener  GestureActor
		want    []observedAnswer
	}{
		{name: "a seat launches the seat under it", asked: AskedGesture{Kind: StructureGestureLaunchSession, By: leftActor.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelStandard}},
			want: []observedAnswer{yes(StructureGestureLaunchSession)}},
		{name: "a launch into a thread is also an entry", asked: AskedGesture{Kind: StructureGestureLaunchSession, Thread: 9, By: leftActor.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelStandard}},
			present: []GestureActor{leftActor}, opener: leftActor,
			want: []observedAnswer{yes(StructureGestureLaunchSession), agreement(StructureGestureEnterThread)}},
		{name: "a stranger launches into the thread of a crew", asked: AskedGesture{Kind: StructureGestureLaunchSession, Thread: 9, By: strangerActor.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelMax}},
			present: []GestureActor{leftActor, strangerActor}, opener: leftActor, want: []observedAnswer{agreement(StructureGestureEnterThread)}},
		{name: "a seat of another crew launches into the thread of this one", asked: AskedGesture{Kind: StructureGestureLaunchSession, Thread: 9, By: elsewhere.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelMax}},
			present: []GestureActor{leftActor, elsewhere}, opener: leftActor, want: []observedAnswer{agreement(StructureGestureEnterThread)}},
		{name: "a level above the limit", asked: AskedGesture{Kind: StructureGestureLaunchSession, By: leftActor.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelMax}},
			want: []observedAnswer{{StructureGestureLaunchSession, StructureVerdictNo, StructureReasonLimitReached}}},
		{name: "a stranger launches outside the crew", asked: AskedGesture{Kind: StructureGestureLaunchSession, By: strangerActor.Asked}},
		{name: "another agent opens with the top seat", asked: AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: strangerActor.Asked, Named: []RecordedActor{strangerActor.Asked, topActor.Asked}},
			want: []observedAnswer{{StructureGestureOpenThread, StructureVerdictYes, StructureReasonNeverRefused}}},
		{name: "a request to the owner is a question", asked: AskedGesture{Kind: StructureGestureWake, Thread: 9, By: leftActor.Asked, Targets: []RecordedActor{ownerActor.Asked, topActor.Asked}},
			present: []GestureActor{leftActor, topActor, ownerActor},
			want:    []observedAnswer{{StructureGestureQuestionOwner, StructureVerdictNo, StructureReasonForbidden}, yes(StructureGestureWake)}},
		{name: "a signal upwards is an alert", asked: AskedGesture{Kind: StructureGestureAlertAbove, Thread: 9, By: lowActor.Asked, Targets: []RecordedActor{leftActor.Asked}},
			present: []GestureActor{leftActor, lowActor},
			want:    []observedAnswer{{StructureGestureAlertAbove, StructureVerdictYes, StructureReasonNeverRefused}}},
		{name: "a signal sideways is a wake-up", asked: AskedGesture{Kind: StructureGestureAlertAbove, Thread: 9, By: leftActor.Asked, Targets: []RecordedActor{rightActor.Asked}},
			present: []GestureActor{leftActor, rightActor}, want: []observedAnswer{yes(StructureGestureWake)}},
		{name: "a level that does not change", asked: AskedGesture{Kind: StructureGestureChangeLevel, By: leftActor.Asked, Targets: []RecordedActor{leftActor.Asked}, Run: AskedRun{Level: CognitiveLevelAdvanced}}},
		{name: "a level under the limit", asked: AskedGesture{Kind: StructureGestureChangeLevel, By: leftActor.Asked, Targets: []RecordedActor{leftActor.Asked}, Run: AskedRun{Level: CognitiveLevelBasic}},
			want: []observedAnswer{{StructureGestureChangeLevel, StructureVerdictNo, StructureReasonLimitReached}}},
		{name: "a guest invited by a seat", asked: AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: leftActor.Asked, Targets: []RecordedActor{guestActor.Asked}},
			present: []GestureActor{leftActor}, want: []observedAnswer{{StructureGestureEnterThread, StructureVerdictNo, StructureReasonOutside}}},
		{name: "a seat leaves by itself", asked: AskedGesture{Kind: StructureGestureLeaveThread, Thread: 9, By: leftActor.Asked},
			present: []GestureActor{leftActor, topActor}, want: []observedAnswer{yes(StructureGestureLeaveThread)}},
		{name: "the seat that opened closes", asked: AskedGesture{Kind: StructureGestureCloseThread, Thread: 9, By: leftActor.Asked},
			present: []GestureActor{topActor}, opener: leftActor, want: []observedAnswer{yes(StructureGestureCloseThread)}},
		{name: "a seat opens from its template", asked: AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: leftActor.Asked, Template: "task", Named: []RecordedActor{lowActor.Asked}},
			want: []observedAnswer{yes(StructureGestureOpenThread)}},
		{name: "a seat opens the same thread without a template", asked: AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: leftActor.Asked, Named: []RecordedActor{lowActor.Asked}},
			want: []observedAnswer{agreement(StructureGestureOpenThread)}},
		{name: "a template of another crew says nothing of this one", asked: AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: elsewhere.Asked, Template: "task", Named: []RecordedActor{lowActor.Asked}},
			want: []observedAnswer{agreement(StructureGestureOpenThread)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			around := GestureSurroundings{Asked: everyone, Present: tc.present, Opener: tc.opener}
			var got []observedAnswer
			for _, observed := range observedCrewWork().Observe(tc.asked, around) {
				got = append(got, observedAnswer{observed.Gesture, observed.Verdict, observed.Reason})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("observed %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAnObservationSaysWhoAskedAndWhatTheyAskedOnly(t *testing.T) {
	around := GestureSurroundings{Asked: []GestureActor{helperActor}, Present: []GestureActor{helperActor}, Opener: leftActor}
	asked := AskedGesture{Kind: StructureGestureRenameThread, Thread: 9, By: helperActor.Asked}
	want := StructureObservation{
		CrewID: observedCrew, StructureID: 4, Version: 2, Gesture: StructureGestureRenameThread,
		Verdict: StructureVerdictAgreement, Reason: StructureReasonNotForeseen, Ground: onThread(PlanThreadConstraintGoal),
		AuthorParty: PlanPartyOwnerAgents, AuthorSeat: "left", AuthorLineage: sessionHelper, ThreadID: 9,
	}
	if got := observedCrewWork().Observe(asked, around); !slices.Equal(got, []StructureObservation{want}) {
		t.Errorf("observed %+v, want %+v", got, want)
	}
}

func TestOnlyTheCrewsAGestureTouchesAreAsked(t *testing.T) {
	elsewhere := actorOf(50, "top", "")
	elsewhere.Hold.CrewID = 41
	around := GestureSurroundings{
		Asked: []GestureActor{leftActor, strangerActor, helperActor, elsewhere}, Present: []GestureActor{leftActor, strangerActor}, Opener: elsewhere,
	}
	wake := AskedGesture{Kind: StructureGestureWake, Thread: 9, By: strangerActor.Asked}
	between := wake
	between.Targets = []RecordedActor{strangerActor.Asked}
	cases := []struct {
		name  string
		asked AskedGesture
		want  []int64
	}{
		{"a wake-up of everyone in the thread", wake, []int64{observedCrew, 41}},
		{"a wake-up between two agents without a seat", between, nil},
		{"a seat of another crew enters", AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: elsewhere.Asked}, []int64{observedCrew, 41}},
		{"an opening by a session launched under a seat", AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: helperActor.Asked}, []int64{observedCrew}},
		{"an opening without a seat", AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: strangerActor.Asked}, nil},
	}
	for _, tc := range cases {
		if got := around.CrewsTouchedBy(tc.asked); !slices.Equal(got, tc.want) {
			t.Errorf("%s: touches %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAnAgentNamedWithoutItsSessionIsTheOneAlreadyThere(t *testing.T) {
	named := RecordedActor{Agent: leftActor.Asked.Agent}
	around := GestureSurroundings{
		Asked: []GestureActor{topActor, {Asked: named, Account: ownerAccount}}, Present: []GestureActor{topActor, leftActor},
	}
	asked := AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: topActor.Asked, Targets: []RecordedActor{named}}
	got := observedCrewWork().Observe(asked, around)
	if len(got) != 1 || got[0].Verdict != StructureVerdictYes || got[0].Reason != StructureReasonForeseen {
		t.Errorf("inviting again a seat already in the thread gives %+v", got)
	}
}

func TestAnAgreementAlreadyGivenCoversWhoArrives(t *testing.T) {
	seatAgreed := func(seat SeatKey) GivenAgreement {
		return GivenAgreement{CrewID: observedCrew, By: CrewMember{Party: PlanPartySeat, Seat: seat}}
	}
	byOwner := GivenAgreement{CrewID: observedCrew, By: CrewMember{Party: PlanPartyOwner}}
	elsewhere := byOwner
	elsewhere.CrewID = 41
	cases := []struct {
		name    string
		given   GivenAgreement
		arrives GestureActor
		enters  bool
	}{
		{name: "nobody agreed", arrives: strangerActor},
		{name: "the seat above agreed, a session without a seat arrives", given: seatAgreed("left"), arrives: strangerActor, enters: true},
		{name: "a seat higher up agreed", given: seatAgreed("top"), arrives: strangerActor, enters: true},
		{name: "the seat that agreed is too low for who arrives", given: seatAgreed("left"), arrives: rightActor},
		{name: "the top agreed for a seat under it", given: seatAgreed("top"), arrives: rightActor, enters: true},
		{name: "the owner agreed", given: byOwner, arrives: rightActor, enters: true},
		{name: "the owner agreed in another crew", given: elsewhere, arrives: rightActor},
		{name: "a no stays a no", given: byOwner, arrives: guestActor},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := observedCrewWork()
			work.Mode = CrewBlocks
			around := GestureSurroundings{Asked: []GestureActor{lowActor, tc.arrives}, Present: []GestureActor{leftActor, lowActor}, Opener: leftActor}
			asked := AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: lowActor.Asked, Targets: []RecordedActor{tc.arrives.Asked}, Given: []GivenAgreement{tc.given}}
			if stopped := work.Settle(asked, around); (stopped == nil) != tc.enters {
				t.Errorf("stopped = %+v, want it to enter: %v", stopped, tc.enters)
			}
		})
	}
}

func TestAnOpeningIsJudgedWithTheTemplateItNames(t *testing.T) {
	elsewhere := actorOf(50, "left", "")
	elsewhere.Hold.CrewID = 41
	for name, tc := range map[string]struct {
		opener   GestureActor
		template PlanThreadKey
	}{
		"a seat of the crew":               {leftActor, "review"},
		"a session launched by that seat":  {helperActor, "review"},
		"the same seat in another crew":    {elsewhere, ""},
		"a session that no crew knows yet": {strangerActor, ""},
	} {
		asked := AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: tc.opener.Asked, Template: "review"}
		judged := observedCrewWork().gesturesOf(asked, GestureSurroundings{Asked: []GestureActor{tc.opener}})
		if len(judged) != 1 || judged[0].Template != tc.template || judged[0].Thread.ID != 0 {
			t.Errorf("%s: judged = %+v, want the template %q", name, judged, tc.template)
		}
	}
}

func TestTheCrewNamedInAnOpeningJudgesItWithItsOwnPlan(t *testing.T) {
	const otherCrew = 41
	named := actorOf(50, "left", "")
	named.Hold.CrewID = otherCrew
	asked := AskedGesture{Kind: StructureGestureOpenThread, Thread: 9, By: leftActor.Asked, Template: "task", Named: []RecordedActor{named.Asked}}
	around := GestureSurroundings{Asked: []GestureActor{leftActor, named}}
	opensForAgents := func(work *CrewWork) {
		work.Situation.Plan.Seats[1].OpensThreads.OnRequestOf = []SeatThreadRequester{SeatThreadForOwnerAgents}
		visit := &work.Situation.Plan.Templates[1]
		visit.Participants = append(visit.Participants, PlanParticipant{Party: PlanPartyOwnerAgents, Entry: PlanParticipantPresent})
	}
	for name, tc := range map[string]struct {
		change      func(work *CrewWork)
		isStopped   bool
		needsAnswer bool
	}{
		"its seat opens for no other agent":     {func(*CrewWork) {}, true, true},
		"its seat opens for the owner's agents": {opensForAgents, false, false},
		"its seat never opens a thread":         {func(work *CrewWork) { work.Situation.Plan.Seats[1].OpensThreads.Total = &PlanCount{} }, true, false},
		"its seat has all its threads open": {func(work *CrewWork) {
			opensForAgents(work)
			work.Situation.Plan.Seats[1].OpensThreads.Total = &PlanCount{AtMost: 2}
		}, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			work := observedCrewWork()
			work.CrewID, work.Mode = otherCrew, CrewBlocks
			for thread := range int64(2) {
				work.Situation.Threads = append(work.Situation.Threads, CrewThread{ID: 20 + thread, Key: "task", OpenedBy: "left"})
			}
			tc.change(&work)
			stopped := work.Settle(asked, around)
			if (stopped != nil) != tc.isStopped || (stopped != nil && (stopped.Needed != nil) != tc.needsAnswer) {
				t.Fatalf("stopped = %+v, want stopped %v, for an agreement %v", stopped, tc.isStopped, tc.needsAnswer)
			}
			if tc.needsAnswer && stopped.Needed.Approver.Seat != "top" {
				t.Errorf("approver = %+v, want the seat above", stopped.Needed.Approver)
			}
		})
	}
}

func TestOnlyCountedGesturesLockTheCrew(t *testing.T) {
	for name, tc := range map[string]struct {
		asked AskedGesture
		want  bool
	}{
		"new launch":      {AskedGesture{Kind: StructureGestureLaunchSession}, true},
		"repeated launch": {AskedGesture{Kind: StructureGestureLaunchSession, Repeats: 9}, false},
		"open thread":     {AskedGesture{Kind: StructureGestureOpenThread}, true},
		"reopen thread":   {AskedGesture{Kind: StructureGestureReopenThread}, true},
		"change level":    {AskedGesture{Kind: StructureGestureChangeLevel}, false},
		"enter thread":    {AskedGesture{Kind: StructureGestureEnterThread}, false},
	} {
		if got := tc.asked.LocksCrew(); got != tc.want {
			t.Errorf("%s: LocksCrew() = %t, want %t", name, got, tc.want)
		}
	}
}
