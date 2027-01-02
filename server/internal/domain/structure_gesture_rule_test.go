package domain

import (
	"strings"
	"testing"
)

const (
	sessionTop int64 = iota + 1
	sessionLeft
	sessionRight
	sessionLow
	sessionHelper
	sessionStranger
)

const ownerAccount int64 = 7

func seatMember(seat SeatKey, lineage int64) CrewMember {
	return CrewMember{Party: PlanPartySeat, Seat: seat, Lineage: lineage}
}

var (
	ownerMember    = CrewMember{Party: PlanPartyOwner, Account: ownerAccount}
	topMember      = seatMember("top", sessionTop)
	leftMember     = seatMember("left", sessionLeft)
	rightMember    = seatMember("right", sessionRight)
	lowMember      = seatMember("low", sessionLow)
	helperMember   = CrewMember{Party: PlanPartyOwnerAgents, Account: ownerAccount, Lineage: sessionHelper}
	strangerMember = CrewMember{Party: PlanPartyOwnerAgents, Account: ownerAccount, Lineage: sessionStranger}
	guestMember    = CrewMember{Party: PlanPartyOutside, Guest: 1}
)

func workingCrew() CrewSituation {
	two := 2
	top, left, right, low := planSeat("top", "", 1), planSeat("left", "top", 2), planSeat("right", "top", 1), planSeat("low", "left", 2)
	top.QuestionsOwner = true
	left.Levels.Lowest = CognitiveLevelStandard
	left.OpensThreads = &SeatThreadOpening{
		Total:       &PlanCount{AtMost: 3},
		Templates:   []SeatThreadTemplate{{Template: "task", AtMost: &two}, {Template: "visit"}},
		OnRequestOf: []SeatThreadRequester{SeatThreadForOutside},
	}
	mayEnter := func(party PlanParty, seat SeatKey) PlanParticipant {
		return PlanParticipant{Party: party, Seat: seat, Entry: PlanParticipantMayEnter}
	}
	task := PlanThread{
		Key: "task", Name: "One task", Participants: []PlanParticipant{presentSeat("left"), mayEnter(PlanPartySeat, "low")},
		End: PlanThreadEnd{Kind: PlanThreadEndsAfterAnswer, Seats: []SeatKey{"left", "low"}},
	}
	visit := PlanThread{
		Key: "visit", Name: "One visit", Participants: []PlanParticipant{presentSeat("left"), mayEnter(PlanPartyOutside, "")},
		End: PlanThreadEnd{Kind: PlanThreadEndsFreely},
	}
	crew := CrewSituation{
		CrewID: 9, IsShared: true,
		Owner: ownerAccount,
		Plan: StructurePlan{
			Seats: []Seat{top, left, right, low},
			Threads: []PlanThread{
				standingThread("owner", PlanParticipant{Party: PlanPartyOwner, Entry: PlanParticipantPresent}, presentSeat("top")),
				standingThread("wide", presentSeat("top"), presentSeat("left"), presentSeat("right")),
				standingThread("deep", presentSeat("left"), presentSeat("low")),
			},
			Templates: []PlanThread{task, visit},
		},
		Sessions: []CrewSession{
			{Lineage: sessionTop, Seat: "top", Level: CognitiveLevelExpert, CanAnswer: true},
			{Lineage: sessionLeft, Seat: "left", LaunchedBy: sessionTop, Level: CognitiveLevelAdvanced, CanAnswer: true},
			{Lineage: sessionRight, Seat: "right", LaunchedBy: sessionTop, Level: CognitiveLevelAdvanced, CanAnswer: true},
			{Lineage: sessionLow, Seat: "low", LaunchedBy: sessionLeft, Level: CognitiveLevelStandard, CanAnswer: true},
			{Lineage: sessionHelper, Under: "left", LaunchedBy: sessionLeft, Level: CognitiveLevelStandard, Ceiling: CognitiveLevelAdvanced, CanAnswer: true},
		},
	}
	for _, thread := range crew.Plan.Threads {
		crew.Threads = append(crew.Threads, standingCrewThread(thread.Key))
	}
	return crew
}

func standingCrewThread(key PlanThreadKey) CrewThread {
	return CrewThread{Key: key, End: PlanThreadEnd{Kind: PlanThreadEndsNever}}
}

func openedThread(key PlanThreadKey, present ...CrewMember) CrewThread {
	crew := workingCrew()
	end := findPlanThread(crew.Plan.Templates, key).End
	if key == "" {
		end = PlanThreadEnd{Kind: PlanThreadEndsFreely}
	}
	return CrewThread{Key: key, OpenedBy: "left", End: end, Present: append([]CrewMember{leftMember}, present...)}
}

type judgedGesture struct {
	name    string
	change  func(*CrewSituation)
	gesture StructureGesture
	verdict StructureVerdict
	reason  StructureAnswerReason
	detail  string
}

func checkGestures(t *testing.T, kind StructureGestureKind, cases []judgedGesture) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			crew := workingCrew()
			if tc.change != nil {
				tc.change(&crew)
			}
			tc.gesture.Kind = kind
			answer := JudgeStructureGesture(crew, tc.gesture)
			if answer.Verdict != tc.verdict || answer.Reason != tc.reason {
				t.Fatalf("got %+v, want %s because %s", answer, tc.verdict, tc.reason)
			}
			if answer.Verdict != StructureVerdictYes && (answer.Why == "" || answer.WhatToDo == "") {
				t.Errorf("no reason or no way out in %+v", answer)
			}
			hasNoGround := answer.Reason == StructureReasonCrewPaused || !tc.gesture.Kind.Valid() || answer.Verdict == StructureVerdictYes
			if (answer.Ground.String() == "") != hasNoGround {
				t.Errorf("the constraint is %q in %+v", answer.Ground, answer)
			}
			if answer.Verdict == StructureVerdictAgreement && answer.Approver.describe() != tc.detail {
				t.Errorf("approver = %s, want %s", answer.Approver.describe(), tc.detail)
			}
			if answer.Verdict == StructureVerdictNo && !strings.Contains(answer.Why+" "+answer.WhatToDo, tc.detail) {
				t.Errorf("%q and %q, want %q in them", answer.Why, answer.WhatToDo, tc.detail)
			}
		})
	}
}

const (
	sayYes       = StructureVerdictYes
	askAgreement = StructureVerdictAgreement
	sayNo        = StructureVerdictNo
)

func withThreads(threads ...CrewThread) func(*CrewSituation) {
	return func(crew *CrewSituation) { crew.Threads = append(crew.Threads, threads...) }
}

func TestTheWorkingCrewFollowsAValidPlan(t *testing.T) {
	if refusal := ValidateStructurePlan(workingCrew().Plan); refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
}

func TestJudgeOpenThread(t *testing.T) {
	visits := withThreads(openedThread("visit"), openedThread("visit"), openedThread("visit"))
	neverOpens := func(crew *CrewSituation) { crew.Plan.Seats[1].OpensThreads = &SeatThreadOpening{Total: &PlanCount{}} }
	checkGestures(t, StructureGestureOpenThread, []judgedGesture{
		{"from a template", nil, StructureGesture{By: leftMember, Template: "task"}, sayYes, StructureReasonForeseen, ""},
		{"naming a listed seat", nil, StructureGesture{By: leftMember, Template: "task", Named: []CrewMember{leftMember, lowMember}}, sayYes, StructureReasonForeseen, ""},
		{"naming another seat", nil, StructureGesture{By: leftMember, Template: "task", Named: []CrewMember{rightMember}}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"naming the owner", nil, StructureGesture{By: leftMember, Named: []CrewMember{ownerMember}}, askAgreement, StructureReasonNotForeseen, "the owner"},
		{"without a template", nil, StructureGesture{By: leftMember}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"by a seat that lists no template", nil, StructureGesture{By: lowMember, Template: "task"}, askAgreement, StructureReasonNotForeseen, `seat "left"`},
		{"from a template that awaits no one else, even with an agreement", func(crew *CrewSituation) {
			crew.Plan.Templates[0].End.Seats = []SeatKey{"low"}
		}, StructureGesture{By: lowMember, Template: "task"}, sayNo, StructureReasonForbidden, "the answer of no one else"},
		{"by a session without a seat", nil, StructureGesture{By: helperMember, Template: "task"}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"at the number of a template", withThreads(openedThread("task"), openedThread("task")), StructureGesture{By: leftMember, Template: "task"}, sayNo, StructureReasonLimitReached, `tell seat "top"`},
		{"at the total", visits, StructureGesture{By: leftMember, Template: "task"}, sayNo, StructureReasonLimitReached, "3 at most"},
		{"at the total, even unforeseen", visits, StructureGesture{By: leftMember}, sayNo, StructureReasonLimitReached, "Propose a change"},
		{"never", neverOpens, StructureGesture{By: leftMember}, sayNo, StructureReasonLimitReached, "never opens"},
		{"naming a guest who is not listed", nil, StructureGesture{By: leftMember, Template: "task", Named: []CrewMember{guestMember}}, sayNo, StructureReasonOutside, `tell seat "top"`},
		{"at the request of the outside", nil, StructureGesture{By: guestMember, Target: seatMember("left", 0)}, sayYes, StructureReasonForeseen, ""},
		{"at the request of the outside, at the total", visits, StructureGesture{By: guestMember, Target: seatMember("left", 0)}, sayNo, StructureReasonLimitReached, "Try again later"},
		{"from outside to a closed seat", nil, StructureGesture{By: guestMember, Target: seatMember("top", 0)}, sayNo, StructureReasonOutside, `crew:9/left`},
		{"from outside when no seat is open", neverOpens, StructureGesture{By: guestMember, Target: seatMember("top", 0)}, sayNo, StructureReasonOutside, "Nothing here is open"},
		{"from another agent to the top", nil, StructureGesture{By: strangerMember, Target: seatMember("top", 0)}, sayYes, StructureReasonNeverRefused, ""},
		{"from another agent to a seat", nil, StructureGesture{By: strangerMember, Target: seatMember("left", 0)}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"from another agent, without any seat", nil, StructureGesture{By: strangerMember}, sayYes, StructureReasonNotConcerned, ""},
	})
}

func TestJudgeEnterThread(t *testing.T) {
	task, colleague := openedThread("task", lowMember), seatMember("low", 99)
	ownerThreadWithGuest := standingCrewThread("owner")
	ownerThreadWithGuest.Present = []CrewMember{topMember, guestMember}
	checkGestures(t, StructureGestureEnterThread, []judgedGesture{
		{"a listed seat", nil, StructureGesture{By: lowMember, Thread: openedThread("task")}, sayYes, StructureReasonForeseen, ""},
		{"inviting a listed seat", nil, StructureGesture{By: leftMember, Target: lowMember, Thread: openedThread("task")}, sayYes, StructureReasonForeseen, ""},
		{"already inside after an agreement", nil, StructureGesture{By: rightMember, Thread: openedThread("task", rightMember)}, sayYes, StructureReasonForeseen, ""},
		{"a second session of a seat", nil, StructureGesture{By: colleague, Thread: task}, askAgreement, StructureReasonNotForeseen, `seat "left"`},
		{"inviting an unlisted seat", nil, StructureGesture{By: leftMember, Target: rightMember, Thread: task}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"another agent of the owner", nil, StructureGesture{By: strangerMember, Thread: task}, askAgreement, StructureReasonNotForeseen, `seat "left"`},
		{"a seat in the thread of the owner", nil, StructureGesture{By: lowMember, Thread: standingCrewThread("owner")}, askAgreement, StructureReasonNotForeseen, "the owner"},
		{"a listed guest", nil, StructureGesture{By: guestMember, Thread: openedThread("visit")}, sayYes, StructureReasonForeseen, ""},
		{"an unlisted guest", nil, StructureGesture{By: guestMember, Thread: task}, sayNo, StructureReasonOutside, `crew:9/left`},
		{"another guest than the one inside", nil, StructureGesture{By: CrewMember{Party: PlanPartyOutside, Guest: 2}, Thread: openedThread("task", guestMember)}, sayNo, StructureReasonOutside, ""},
		{"the owner inviting a guest into a task", nil, StructureGesture{By: ownerMember, Target: guestMember, Thread: task}, sayYes, StructureReasonNeverRefused, ""},
		{"the owner inviting a guest into their own thread", nil, StructureGesture{By: ownerMember, Target: guestMember, Thread: standingCrewThread("owner")}, sayNo, StructureReasonOutside, "Invite them into another thread"},
		{"a seat inviting an unlisted guest", nil, StructureGesture{By: leftMember, Target: guestMember, Thread: task}, sayNo, StructureReasonOutside, `tell seat "top"`},
		{"a guest already in a thread of the owner", nil, StructureGesture{By: guestMember, Thread: ownerThreadWithGuest}, sayYes, StructureReasonForeseen, ""},
		{"another guest in that thread", nil, StructureGesture{By: CrewMember{Party: PlanPartyOutside, Guest: 2}, Thread: ownerThreadWithGuest}, sayNo, StructureReasonOutside, ""},
		{"a second session whose lineage is not known yet", nil, StructureGesture{By: leftMember, Target: seatMember("low", 0), Thread: task}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
	})
}

func TestJudgeLeaveThread(t *testing.T) {
	task := openedThread("task", lowMember, rightMember, guestMember)
	checkGestures(t, StructureGestureLeaveThread, []judgedGesture{
		{"a seat that may enter", nil, StructureGesture{By: lowMember, Thread: task}, sayYes, StructureReasonForeseen, ""},
		{"a guest", nil, StructureGesture{By: guestMember, Thread: task}, sayYes, StructureReasonForeseen, ""},
		{"one of two sessions of a seat", nil, StructureGesture{By: leftMember, Thread: openedThread("task", seatMember("left", 99))}, sayYes, StructureReasonForeseen, ""},
		{"removing another seat", nil, StructureGesture{By: leftMember, Target: rightMember, Thread: task}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"a seat the template keeps", nil, StructureGesture{By: leftMember, Thread: task}, sayNo, StructureReasonForbidden, "until it ends"},
		{"a seat of a standing thread", nil, StructureGesture{By: lowMember, Thread: standingCrewThread("deep")}, sayNo, StructureReasonForbidden, `tell seat "left"`},
		{"a guest removing a seat", nil, StructureGesture{By: guestMember, Target: lowMember, Thread: task}, sayNo, StructureReasonOutside, ""},
	})
}

func TestJudgeLaunchSession(t *testing.T) {
	launch := func(by CrewMember, seat SeatKey, level CognitiveLevel) StructureGesture {
		return StructureGesture{By: by, Target: CrewMember{Party: PlanPartySeat, Seat: seat}, Level: level}
	}
	underTop := func(limit int) func(*CrewSituation) {
		return func(crew *CrewSituation) { crew.Plan.Seats[0].SessionsUnder = &limit }
	}
	checkGestures(t, StructureGestureLaunchSession, []judgedGesture{
		{"by the seat above", nil, launch(leftMember, "low", CognitiveLevelBasic), sayYes, StructureReasonForeseen, ""},
		{"a colleague", nil, launch(leftMember, "left", CognitiveLevelStandard), sayYes, StructureReasonForeseen, ""},
		{"under the total", underTop(5), launch(leftMember, "low", CognitiveLevelBasic), sayYes, StructureReasonForeseen, ""},
		{"by the owner past the number", nil, launch(ownerMember, "right", CognitiveLevelMax), sayYes, StructureReasonNeverRefused, ""},
		{"in a seat further down", nil, launch(topMember, "low", CognitiveLevelBasic), askAgreement, StructureReasonNotForeseen, "the owner"},
		{"without a seat", nil, launch(leftMember, "", CognitiveLevelAdvanced), askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"by another agent", nil, launch(strangerMember, "low", CognitiveLevelBasic), askAgreement, StructureReasonNotForeseen, `seat "left"`},
		{"at the number of the seat", nil, launch(topMember, "right", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, "held by 1 of 1"},
		{"at the total above, the session without a seat counted", underTop(4), launch(leftMember, "low", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, "4 sessions"},
		{"at the total of the launcher, its session without a seat counted", func(crew *CrewSituation) {
			two := 2
			crew.Plan.Seats[1].SessionsUnder = &two
		}, launch(leftMember, "low", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, "2 sessions"},
		{"without a seat at the total above", underTop(4), launch(leftMember, "", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, "4 at most"},
		{"without a seat under a seat that never has any", func(crew *CrewSituation) {
			never := 0
			crew.Plan.Seats[3].SessionsUnder = &never
		}, launch(lowMember, "", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, "ever launched"},
		{"above the highest level", nil, launch(leftMember, "low", CognitiveLevelMax), sayNo, StructureReasonLimitReached, `"expert" at most`},
		{"below the lowest level", nil, launch(topMember, "left", CognitiveLevelBasic), sayNo, StructureReasonLimitReached, `between "standard" and "expert"`},
		{"without a seat above its launcher", nil, launch(leftMember, "", CognitiveLevelExpert), sayNo, StructureReasonLimitReached, `"advanced" at most`},
		{"by a session without a seat", nil, launch(helperMember, "low", CognitiveLevelBasic), sayNo, StructureReasonForbidden, `tell seat "left"`},
		{"from outside", nil, launch(guestMember, "low", CognitiveLevelBasic), sayNo, StructureReasonOutside, ""},
		{"in a seat the plan lacks", nil, launch(topMember, "gone", CognitiveLevelBasic), sayNo, StructureReasonForbidden, "no seat"},
	})
}

func TestJudgeCloseThread(t *testing.T) {
	answered := func(asked, by CrewMember) CrewThread {
		task := openedThread("task", lowMember)
		task.Answers = []CrewAnswer{{Asked: asked, By: by}}
		return task
	}
	forOwner := answered(ownerMember, ownerMember)
	forOwner.End.Owner = true
	answeredForOwner := answered(ownerMember, topMember)
	answeredForOwner.End.Owner = true
	stuck := openedThread("task")
	stuck.End.Seats = []SeatKey{"left"}
	left := openedThread("visit")
	left.OpenedBy, left.AboveOpener = "gone", []SeatKey{"left", "top"}
	unanswered := openedThread("task")
	unanswered.OpenedBy, unanswered.AboveOpener = "gone", []SeatKey{"left"}
	checkGestures(t, StructureGestureCloseThread, []judgedGesture{
		{"left by a seat the plan lost, by the seat above", nil, StructureGesture{By: leftMember, Thread: left}, sayYes, StructureReasonForeseen, ""},
		{"left by a seat the plan lost, by another seat", nil, StructureGesture{By: rightMember, Thread: left}, askAgreement, StructureReasonNotForeseen, "the owner"},
		{"left by a seat the plan lost, before the answer", nil, StructureGesture{By: leftMember, Thread: unanswered}, sayNo, StructureReasonForbidden, "none was given"},
		{"that ends freely", nil, StructureGesture{By: leftMember, Thread: openedThread("visit")}, sayYes, StructureReasonForeseen, ""},
		{"after the answer", nil, StructureGesture{By: leftMember, Thread: answered(lowMember, lowMember)}, sayYes, StructureReasonForeseen, ""},
		{"after an answer given higher for an empty seat", nil, StructureGesture{By: leftMember, Thread: answered(lowMember, topMember)}, sayYes, StructureReasonForeseen, ""},
		{"after the answer of the owner", nil, StructureGesture{By: leftMember, Thread: forOwner}, sayYes, StructureReasonForeseen, ""},
		{"after a seat answered for the owner", nil, StructureGesture{By: leftMember, Thread: answeredForOwner}, sayNo, StructureReasonForbidden, "none was given"},
		{"when no one else is awaited", nil, StructureGesture{By: leftMember, Thread: stuck}, sayNo, StructureReasonForbidden, "only the owner closes it"},
		{"by the owner before any answer", nil, StructureGesture{By: ownerMember, Thread: openedThread("task")}, sayYes, StructureReasonNeverRefused, ""},
		{"by a seat that takes no part", nil, StructureGesture{By: rightMember, Thread: openedThread("visit")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"before the answer", nil, StructureGesture{By: leftMember, Thread: openedThread("task")}, sayNo, StructureReasonForbidden, `Make a request to seat "low"`},
		{"after an answer of the seat that opened it", nil, StructureGesture{By: lowMember, Thread: answered(leftMember, leftMember)}, sayNo, StructureReasonForbidden, "none was given"},
		{"after that seat answered for an empty one", nil, StructureGesture{By: leftMember, Thread: answered(lowMember, leftMember)}, sayNo, StructureReasonForbidden, "none was given"},
		{"after an answer from someone else", nil, StructureGesture{By: leftMember, Thread: answered(rightMember, rightMember)}, sayNo, StructureReasonForbidden, "none was given"},
		{"a standing thread", nil, StructureGesture{By: topMember, Thread: standingCrewThread("wide")}, sayNo, StructureReasonForbidden, "tell the owner"},
		{"from outside", nil, StructureGesture{By: guestMember, Thread: openedThread("visit", guestMember)}, sayNo, StructureReasonOutside, ""},
	})
}

func TestJudgeWake(t *testing.T) {
	checkGestures(t, StructureGestureWake, []judgedGesture{
		{"itself", nil, StructureGesture{By: lowMember, Target: lowMember}, sayYes, StructureReasonForeseen, ""},
		{"a seat of a shared thread", nil, StructureGesture{By: leftMember, Target: rightMember}, sayYes, StructureReasonForeseen, ""},
		{"a seat of this thread", nil, StructureGesture{By: leftMember, Target: lowMember, Thread: openedThread("task")}, sayYes, StructureReasonForeseen, ""},
		{"a seat without a shared thread", nil, StructureGesture{By: lowMember, Target: rightMember}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"a seat that is not in this thread", nil, StructureGesture{By: leftMember, Target: rightMember, Thread: openedThread("task")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"from another agent", nil, StructureGesture{By: strangerMember, Target: lowMember}, askAgreement, StructureReasonNotForeseen, `seat "left"`},
		{"from a guest of the thread", nil, StructureGesture{By: guestMember, Target: leftMember, Thread: openedThread("visit")}, sayYes, StructureReasonForeseen, ""},
		{"from outside", nil, StructureGesture{By: guestMember, Target: lowMember}, sayNo, StructureReasonOutside, `crew:9/left`},
	})
}

func TestJudgeQuestionOwner(t *testing.T) {
	checkGestures(t, StructureGestureQuestionOwner, []judgedGesture{
		{"a seat that may", nil, StructureGesture{By: topMember}, sayYes, StructureReasonForeseen, ""},
		{"a session without a seat", nil, StructureGesture{By: helperMember}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"a seat that may not", nil, StructureGesture{By: lowMember}, sayNo, StructureReasonForbidden, `tell seat "left"`},
		{"from outside", nil, StructureGesture{By: guestMember}, sayNo, StructureReasonOutside, ""},
	})
}

func TestJudgeRenameThread(t *testing.T) {
	checkGestures(t, StructureGestureRenameThread, []judgedGesture{
		{"by the owner", nil, StructureGesture{By: ownerMember, Thread: openedThread("task")}, sayYes, StructureReasonNeverRefused, ""},
		{"opened without a template", nil, StructureGesture{By: leftMember, Thread: openedThread("")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"opened from a template", nil, StructureGesture{By: leftMember, Thread: openedThread("task")}, sayNo, StructureReasonForbidden, "fixed"},
		{"standing", nil, StructureGesture{By: topMember, Thread: standingCrewThread("wide")}, sayNo, StructureReasonForbidden, "fixed"},
		{"from outside", nil, StructureGesture{By: guestMember, Thread: openedThread("")}, sayNo, StructureReasonOutside, ""},
	})
}

func TestJudgeReopenThread(t *testing.T) {
	checkGestures(t, StructureGestureReopenThread, []judgedGesture{
		{"by the seat that opened it", nil, StructureGesture{By: leftMember, Thread: openedThread("task")}, sayYes, StructureReasonForeseen, ""},
		{"by another seat", nil, StructureGesture{By: lowMember, Thread: openedThread("task")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"opened without a template", nil, StructureGesture{By: leftMember, Thread: openedThread("")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"at the number", withThreads(openedThread("task"), openedThread("task")), StructureGesture{By: lowMember, Thread: openedThread("task")}, sayNo, StructureReasonLimitReached, "2 at most"},
		{"closed by the owner, still in the plan", nil, StructureGesture{By: topMember, Thread: standingCrewThread("wide")}, sayNo, StructureReasonForbidden, "only the owner reopens it"},
		{"removed from the plan", nil, StructureGesture{By: topMember, Thread: standingCrewThread("gone")}, sayNo, StructureReasonForbidden, "removed"},
		{"from outside", nil, StructureGesture{By: guestMember, Thread: openedThread("visit")}, sayNo, StructureReasonOutside, ""},
	})
}

func TestJudgeChangeLevel(t *testing.T) {
	checkGestures(t, StructureGestureChangeLevel, []judgedGesture{
		{"its own, in a handoff or not", nil, StructureGesture{By: leftMember, Level: CognitiveLevelExpert}, sayYes, StructureReasonForeseen, ""},
		{"of a seat below", nil, StructureGesture{By: topMember, Target: lowMember, Level: CognitiveLevelBasic}, sayYes, StructureReasonForeseen, ""},
		{"of a session outside the crew", nil, StructureGesture{By: strangerMember, Level: CognitiveLevelMax}, sayYes, StructureReasonNotConcerned, ""},
		{"of a seat beside", nil, StructureGesture{By: rightMember, Target: leftMember, Level: CognitiveLevelStandard}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"above the highest", nil, StructureGesture{By: leftMember, Level: CognitiveLevelMax}, sayNo, StructureReasonLimitReached, `Keep level "advanced"`},
		{"below the lowest", nil, StructureGesture{By: leftMember, Level: CognitiveLevelBasic}, sayNo, StructureReasonLimitReached, `Keep level "advanced"`},
		{"above the one that launched it", nil, StructureGesture{By: helperMember, Level: CognitiveLevelExpert}, sayNo, StructureReasonLimitReached, `"advanced" at most`},
		{"from outside", nil, StructureGesture{By: guestMember, Target: leftMember, Level: CognitiveLevelExpert}, sayNo, StructureReasonOutside, ""},
	})
}

func TestReplyingAndAlertingUpwardsAreNeverRefused(t *testing.T) {
	pause := func(crew *CrewSituation) { crew.Absences = []CrewAbsence{{Seat: "right"}} }
	checkGestures(t, StructureGestureReply, []judgedGesture{
		{"a guest", nil, StructureGesture{By: guestMember, Target: leftMember}, sayYes, StructureReasonNeverRefused, ""},
		{"during a pause", pause, StructureGesture{By: lowMember, Target: rightMember}, sayYes, StructureReasonNeverRefused, ""},
	})
	checkGestures(t, StructureGestureAlertAbove, []judgedGesture{
		{"two seats higher, during a pause", pause, StructureGesture{By: lowMember, Target: topMember}, sayYes, StructureReasonNeverRefused, ""},
		{"the top to the owner", nil, StructureGesture{By: topMember, Target: ownerMember}, sayYes, StructureReasonNeverRefused, ""},
		{"a session without a seat to its launcher", nil, StructureGesture{By: helperMember, Target: leftMember}, sayYes, StructureReasonNeverRefused, ""},
		{"sideways, which is a wake-up", nil, StructureGesture{By: lowMember, Target: rightMember}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
		{"past the seats above, which is a question", nil, StructureGesture{By: lowMember, Target: ownerMember}, sayNo, StructureReasonForbidden, `tell seat "left"`},
	})
}

func TestAPausedCrewStartsNothingNew(t *testing.T) {
	task := openedThread("task", lowMember)
	task.Answers = []CrewAnswer{{Asked: lowMember, By: lowMember}}
	for _, tc := range []struct {
		name    string
		gesture StructureGesture
		stopped bool
	}{
		{"open", StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Template: "task"}, true},
		{"reopen", StructureGesture{Kind: StructureGestureReopenThread, By: leftMember, Thread: task}, true},
		{"invite", StructureGesture{Kind: StructureGestureEnterThread, By: leftMember, Target: lowMember, Thread: openedThread("task")}, true},
		{"launch elsewhere", StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Target: lowMember, Level: CognitiveLevelBasic}, true},
		{"wake another seat", StructureGesture{Kind: StructureGestureWake, By: leftMember, Target: lowMember}, true},
		{"launch in the missing seat", StructureGesture{Kind: StructureGestureLaunchSession, By: topMember, Target: rightMember, Level: CognitiveLevelBasic}, false},
		{"close", StructureGesture{Kind: StructureGestureCloseThread, By: leftMember, Thread: task}, false},
		{"hand off", StructureGesture{Kind: StructureGestureChangeLevel, By: leftMember, Level: CognitiveLevelStandard}, false},
		{"the owner opens", StructureGesture{Kind: StructureGestureOpenThread, By: ownerMember}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			crew := workingCrew()
			crew.Sessions = append(crew.Sessions[:2:2], crew.Sessions[3:]...)
			crew.Absences = []CrewAbsence{{Seat: "right"}}
			answer := JudgeStructureGesture(crew, tc.gesture)
			if stopped := answer.Reason == StructureReasonCrewPaused; stopped != tc.stopped {
				t.Fatalf("got %+v, want stopped = %t", answer, tc.stopped)
			}
			if tc.stopped && !strings.Contains(answer.Why, `seat "right"`) {
				t.Errorf("why = %q, want the missing seat", answer.Why)
			}
			if !tc.stopped && answer.Verdict != StructureVerdictYes {
				t.Errorf("got %+v, want yes", answer)
			}
		})
	}
}

func TestNobodyAcceptsTheirOwnRequest(t *testing.T) {
	unplanned := func(by CrewMember) StructureGesture {
		return StructureGesture{Kind: StructureGestureOpenThread, By: by, Target: seatMember("left", 0), Named: []CrewMember{rightMember}}
	}
	absent := func(crew *CrewSituation, session int64) {
		for index := range crew.Sessions {
			if crew.Sessions[index].Lineage == session {
				crew.Sessions[index].CanAnswer = false
			}
		}
	}
	for _, tc := range []struct {
		name     string
		change   func(*CrewSituation)
		by       CrewMember
		approver string
	}{
		{"the seat above, even when it launched the session", nil, leftMember, `seat "top"`},
		{"a session without a seat counts as its launcher", nil, helperMember, `seat "top"`},
		{"not a colleague of the same seat", func(crew *CrewSituation) {
			crew.Sessions = append(crew.Sessions, CrewSession{Lineage: 99, Seat: "left", CanAnswer: true})
		}, leftMember, `seat "top"`},
		{"absent, so one seat higher", func(crew *CrewSituation) { absent(crew, sessionTop) }, leftMember, "the owner"},
		{"not a session the requester launched", func(crew *CrewSituation) {
			crew.Sessions[0].LaunchedBy = sessionStranger
		}, strangerMember, "the owner"},
		{"its colleague launched by someone else", func(crew *CrewSituation) {
			crew.Sessions[0].LaunchedBy = sessionStranger
			crew.Sessions = append(crew.Sessions, CrewSession{Lineage: 99, Seat: "top", CanAnswer: true})
		}, strangerMember, `seat "top"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			crew := workingCrew()
			if tc.change != nil {
				tc.change(&crew)
			}
			answer := JudgeStructureGesture(crew, unplanned(tc.by))
			if answer.Verdict != StructureVerdictAgreement || answer.Approver.describe() != tc.approver {
				t.Errorf("got %+v, want the agreement of %s", answer, tc.approver)
			}
		})
	}
}

func TestAnUnknownGestureIsRefused(t *testing.T) {
	checkGestures(t, "dance", []judgedGesture{
		{"by a seat", nil, StructureGesture{By: lowMember}, sayNo, StructureReasonForbidden, "does not know"},
	})
}

func TestAnotherPersonCountsAsTheOutside(t *testing.T) {
	person := CrewMember{Party: PlanPartyOwner, Account: 8}
	agent := CrewMember{Party: PlanPartyOwnerAgents, Account: 8, Lineage: 80}
	checkGestures(t, StructureGestureCloseThread, []judgedGesture{
		{"closing", nil, StructureGesture{By: person, Thread: openedThread("visit", person)}, sayNo, StructureReasonOutside, ""},
		{"an owner who is not known", func(crew *CrewSituation) { crew.Owner = 0 }, StructureGesture{By: CrewMember{Party: PlanPartyOwner}, Thread: openedThread("visit")}, sayNo, StructureReasonOutside, ""},
	})
	checkGestures(t, StructureGestureEnterThread, []judgedGesture{
		{"invited by the owner into their own thread", nil, StructureGesture{By: ownerMember, Target: person, Thread: standingCrewThread("owner")}, sayNo, StructureReasonOutside, ""},
		{"an agent of that person", nil, StructureGesture{By: agent, Thread: openedThread("task", person)}, sayNo, StructureReasonOutside, ""},
	})
	answered := openedThread("task")
	answered.End.Owner = true
	answered.Answers = []CrewAnswer{{Asked: person, By: person}}
	checkGestures(t, StructureGestureCloseThread, []judgedGesture{
		{"their answer is not that of the owner", nil, StructureGesture{By: leftMember, Thread: answered}, sayNo, StructureReasonForbidden, "none was given"},
	})
}

func TestARefusalToTheOutsideNamesNoClosedSeat(t *testing.T) {
	crew := workingCrew()
	full := workingCrew()
	full.Threads = append(full.Threads, openedThread("visit"), openedThread("visit"), openedThread("visit"))
	paused := workingCrew()
	paused.Absences = []CrewAbsence{{Seat: "right"}}
	for _, situation := range []CrewSituation{crew, full, paused} {
		for _, kind := range AllStructureGestureKinds() {
			for _, seat := range []SeatKey{"top", "left", "right", "low"} {
				answer := JudgeStructureGesture(situation, StructureGesture{
					Kind: kind, By: guestMember, Target: seatMember(seat, 0), Thread: openedThread("task"),
				})
				text := strings.ReplaceAll(answer.Why+" "+answer.WhatToDo, SeatAddress(9, "left"), "an open seat")
				for _, secret := range []string{`"top"`, `"right"`, `"low"`, "structure", "plan ", "crew"} {
					if strings.Contains(text, secret) {
						t.Errorf("%s: %q tells the outside about %s", kind, text, secret)
					}
				}
			}
		}
	}
}

func TestALiftedPauseDoesNotComeBackForTheSameAbsence(t *testing.T) {
	gesture := StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Template: "task"}
	for _, tc := range []struct {
		name     string
		absences []CrewAbsence
		reason   StructureAnswerReason
	}{
		{"lifted", []CrewAbsence{{Seat: "right", PauseLifted: true}}, StructureReasonForeseen},
		{"another seat is missing", []CrewAbsence{{Seat: "right", PauseLifted: true}, {Seat: "low"}}, StructureReasonCrewPaused},
	} {
		crew := workingCrew()
		crew.Absences = tc.absences
		if answer := JudgeStructureGesture(crew, gesture); answer.Reason != tc.reason {
			t.Errorf("%s: got %+v, want %s", tc.name, answer, tc.reason)
		}
	}
}

func TestAWakeUpWithoutAReceiverIsForEveryoneInTheThread(t *testing.T) {
	alone := openedThread("")
	alone.Present = append(alone.Present, ownerMember)
	paused := func(crew *CrewSituation) { crew.Absences = []CrewAbsence{{Seat: "right"}} }
	checkGestures(t, StructureGestureWake, []judgedGesture{
		{"in its thread", nil, StructureGesture{By: leftMember, Thread: openedThread("task", lowMember)}, sayYes, StructureReasonForeseen, ""},
		{"alone with the owner, during a pause", paused, StructureGesture{By: leftMember, Thread: alone}, sayYes, StructureReasonForeseen, ""},
		{"with another seat, during a pause", paused, StructureGesture{By: leftMember, Thread: openedThread("task", lowMember)}, sayNo, StructureReasonCrewPaused, ""},
		{"in a thread it takes no part in", nil, StructureGesture{By: rightMember, Thread: openedThread("task")}, askAgreement, StructureReasonNotForeseen, `seat "top"`},
	})
}

func TestAPauseNeverStopsARequestBetweenTwoAgentsWithoutASeat(t *testing.T) {
	asking := CrewMember{Party: PlanPartyOwnerAgents, Account: ownerAccount, Lineage: 801}
	asked := CrewMember{Party: PlanPartyOwnerAgents, Account: ownerAccount, Lineage: 802}
	shared := openedThread("", asking, asked)
	paused := func(crew *CrewSituation) { crew.Absences = []CrewAbsence{{Seat: "right"}} }
	checkGestures(t, StructureGestureWake, []judgedGesture{
		{"where a seat takes part", paused, StructureGesture{By: asking, Target: asked, Thread: shared}, sayYes, StructureReasonForeseen, ""},
		{"to the seat", paused, StructureGesture{By: asking, Target: leftMember, Thread: shared}, sayNo, StructureReasonCrewPaused, ""},
		{"to everyone", paused, StructureGesture{By: asking, Thread: shared}, sayNo, StructureReasonCrewPaused, ""},
	})
}

func TestAnUnknownLevelNeverFits(t *testing.T) {
	forget := func(crew *CrewSituation) {
		for index := range crew.Sessions {
			crew.Sessions[index].Level, crew.Sessions[index].Ceiling = "", ""
		}
	}
	checkGestures(t, StructureGestureLaunchSession, []judgedGesture{
		{"in a seat", nil, StructureGesture{By: leftMember, Target: seatMember("low", 0)}, sayNo, StructureReasonLimitReached, "An unknown level never fits"},
		{"in a seat up to the highest level", func(crew *CrewSituation) { crew.Plan.Seats[3].Levels.Highest = CognitiveLevelMax }, StructureGesture{By: leftMember, Target: seatMember("low", 0)}, sayNo, StructureReasonLimitReached, ""},
		{"without a seat, by a session of unknown level", forget, StructureGesture{By: leftMember, Level: CognitiveLevelStandard}, sayNo, StructureReasonLimitReached, `"basic" at most`},
	})
	checkGestures(t, StructureGestureChangeLevel, []judgedGesture{
		{"a handoff to an unknown level", nil, StructureGesture{By: leftMember}, sayNo, StructureReasonLimitReached, `Keep level "advanced", or choose`},
		{"a handoff stays possible without a known ceiling", forget, StructureGesture{By: helperMember, Level: CognitiveLevelBasic}, sayYes, StructureReasonForeseen, ""},
	})
}

func TestGesturesOfOneCallAreCountedTogether(t *testing.T) {
	open := StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Template: "task"}
	visit := StructureGesture{Kind: StructureGestureOpenThread, By: guestMember, Target: seatMember("left", 0)}
	launch := StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Target: seatMember("low", 0), Level: CognitiveLevelBasic}
	helper := StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Level: CognitiveLevelBasic}
	task := openedThread("task")
	task.ID = 5
	enter := func(lineage int64) StructureGesture {
		return StructureGesture{Kind: StructureGestureEnterThread, By: leftMember, Target: seatMember("low", lineage), Thread: task}
	}
	stranger := StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Named: []CrewMember{ownerMember}}
	for _, tc := range []struct {
		name     string
		gestures []StructureGesture
		verdict  StructureVerdict
		approver string
	}{
		{"nothing", nil, sayYes, ""},
		{"threads under the number", []StructureGesture{open, open}, sayYes, ""},
		{"threads past the number of a template", []StructureGesture{open, open, open}, sayNo, ""},
		{"threads past the total", []StructureGesture{open, visit, visit, open}, sayNo, ""},
		{"one session where one place is left", []StructureGesture{launch}, sayYes, ""},
		{"two sessions where one place is left", []StructureGesture{launch, launch}, sayNo, ""},
		{"a session to agree on counts too", []StructureGesture{helper, launch}, sayNo, ""},
		{"two sessions of a seat in one thread", []StructureGesture{enter(sessionLow), enter(99)}, askAgreement, `seat "top"`},
		{"two agreements go to the higher one", []StructureGesture{helper, stranger}, askAgreement, "the owner"},
		{"an agreement and a yes", []StructureGesture{helper, open}, askAgreement, `seat "top"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			crew := workingCrew()
			five := 5
			if tc.name == "a session to agree on counts too" {
				crew.Plan.Seats[0].SessionsUnder = &five
			}
			known := len(crew.Sessions) + len(crew.Threads)
			answer := JudgeStructureGestures(crew, tc.gestures)
			if answer.Verdict != tc.verdict || (tc.approver != "" && answer.Approver.describe() != tc.approver) {
				t.Errorf("got %+v, want %s of %q", answer, tc.verdict, tc.approver)
			}
			if len(crew.Sessions)+len(crew.Threads) != known {
				t.Error("the situation of the caller was changed")
			}
		})
	}
}

func TestAnAutomaticAnswerIsNotAnAnswerOfTheOwner(t *testing.T) {
	task := openedThread("task")
	task.End.Owner = true
	task.Answers = []CrewAnswer{{Asked: ownerMember, By: ownerMember, IsAutomatic: true}}
	checkGestures(t, StructureGestureCloseThread, []judgedGesture{
		{"closing", nil, StructureGesture{By: leftMember, Thread: task}, sayNo, StructureReasonForbidden, "none was given"},
	})
}

func TestAPauseLeavesAloneWhatIsNotNew(t *testing.T) {
	task := openedThread("task", lowMember)
	meeting := CrewThread{OpenedBy: "top", End: PlanThreadEnd{Kind: PlanThreadEndsFreely}, Present: []CrewMember{topMember, strangerMember}}
	launch := StructureGesture{Kind: StructureGestureLaunchSession, By: topMember, Target: seatMember("right", 0), Level: CognitiveLevelBasic}
	open := func(named ...CrewMember) StructureGesture {
		return StructureGesture{Kind: StructureGestureOpenThread, By: topMember, Named: named}
	}
	enter := func(entering CrewMember, thread CrewThread) StructureGesture {
		return StructureGesture{Kind: StructureGestureEnterThread, By: topMember, Target: entering, Thread: thread}
	}
	newRight, wide := seatMember("right", 0), standingCrewThread("wide")
	elsewhere := StructureGesture{Kind: StructureGestureOpenThread, By: strangerMember}
	toTop := StructureGesture{Kind: StructureGestureOpenThread, By: strangerMember, Target: seatMember("top", 0)}
	writing := StructureGesture{Kind: StructureGestureEnterThread, By: lowMember, Thread: task}
	for _, tc := range []struct {
		name     string
		gestures []StructureGesture
		verdict  StructureVerdict
		reason   StructureAnswerReason
	}{
		{"a thread that concerns no seat", []StructureGesture{elsewhere}, sayYes, StructureReasonNotConcerned},
		{"writing where one already is", []StructureGesture{writing}, sayYes, StructureReasonForeseen},
		{"entering a new thread", []StructureGesture{{Kind: StructureGestureEnterThread, By: lowMember, Thread: openedThread("task")}}, sayNo, StructureReasonCrewPaused},
		{"another agent of the owner opening with the top", []StructureGesture{toTop}, sayYes, StructureReasonNeverRefused},
		{"another agent of the owner writing to the top there", []StructureGesture{{Kind: StructureGestureWake, By: strangerMember, Target: topMember, Thread: meeting}}, sayYes, StructureReasonForeseen},
		{"another agent of the owner opening with a seat", []StructureGesture{{Kind: StructureGestureOpenThread, By: strangerMember, Target: seatMember("left", 0)}}, sayNo, StructureReasonCrewPaused},
		{"filling the seat through a standing thread", []StructureGesture{launch, enter(newRight, wide)}, sayYes, StructureReasonForeseen},
		{"the entry before the launch", []StructureGesture{enter(newRight, wide), launch}, sayYes, StructureReasonForeseen},
		{"filling the seat in a new thread, agreed as usual", []StructureGesture{open(topMember, newRight), launch}, askAgreement, StructureReasonNotForeseen},
		{"filling the seat and inviting another", []StructureGesture{launch, enter(leftMember, wide)}, sayNo, StructureReasonCrewPaused},
		{"filling the seat in a thread with another", []StructureGesture{launch, open(newRight, leftMember)}, sayNo, StructureReasonCrewPaused},
		{"filling the seat and opening something else", []StructureGesture{launch, open()}, sayNo, StructureReasonCrewPaused},
		{"the same entry without the launch", []StructureGesture{enter(newRight, wide)}, sayNo, StructureReasonCrewPaused},
		{"filling the seat past its level", []StructureGesture{{
			Kind: StructureGestureLaunchSession, By: topMember, Target: newRight, Level: CognitiveLevelMax,
		}, enter(newRight, wide)}, sayNo, StructureReasonLimitReached},
	} {
		t.Run(tc.name, func(t *testing.T) {
			crew := workingCrew()
			crew.Sessions = append(crew.Sessions[:2:2], crew.Sessions[3:]...)
			crew.Absences = []CrewAbsence{{Seat: "right"}}
			answer := JudgeStructureGestures(crew, tc.gestures)
			if answer.Verdict != tc.verdict || answer.Reason != tc.reason {
				t.Errorf("got %+v, want %s because %s", answer, tc.verdict, tc.reason)
			}
		})
	}
}

func TestASessionLaunchedSecondAsksToJoinItsColleague(t *testing.T) {
	task := openedThread("task", lowMember)
	task.ID = 5
	newLow := seatMember("low", 0)
	answer := JudgeStructureGestures(workingCrew(), []StructureGesture{
		{Kind: StructureGestureLaunchSession, By: leftMember, Target: newLow, Level: CognitiveLevelBasic},
		{Kind: StructureGestureEnterThread, By: leftMember, Target: newLow, Thread: task},
	})
	if answer.Verdict != askAgreement || answer.Approver.Seat != "top" {
		t.Errorf("got %+v, want the agreement of the seat above both", answer)
	}
}

func TestLimitsLoweredBelowExistingAllowNothingNewUntilBelow(t *testing.T) {
	launchLow := StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Target: seatMember("low", 0), Level: CognitiveLevelBasic}
	openTask := StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Template: "task"}
	two := 2
	one := 1
	checkGestures(t, StructureGestureLaunchSession, []judgedGesture{
		{"held_by lowered below existing", func(crew *CrewSituation) {
			crew.Sessions = append(crew.Sessions, CrewSession{Lineage: 99, Seat: "low", Level: CognitiveLevelStandard, CanAnswer: true})
			crew.Plan.Seats[3].HeldBy = PlanCount{AtMost: 1}
		}, launchLow, sayNo, StructureReasonLimitReached, "held by 2 of 1"},
		{"sessions_under lowered below existing", func(crew *CrewSituation) {
			crew.Plan.Seats[0].SessionsUnder = &two
		}, launchLow, sayNo, StructureReasonLimitReached, "4 sessions under"},
	})
	checkGestures(t, StructureGestureOpenThread, []judgedGesture{
		{"total threads lowered below existing", func(crew *CrewSituation) {
			crew.Threads = append(crew.Threads, openedThread("visit"), openedThread("visit"), openedThread("visit"))
			crew.Plan.Seats[1].OpensThreads.Total = &PlanCount{AtMost: 2}
		}, openTask, sayNo, StructureReasonLimitReached, "3 threads open, for 2 at most"},
		{"template limit lowered below existing", func(crew *CrewSituation) {
			crew.Threads = append(crew.Threads, openedThread("task"), openedThread("task"))
			crew.Plan.Seats[1].OpensThreads.Templates[0].AtMost = &one
		}, openTask, sayNo, StructureReasonLimitReached, "2 threads open from template"},
	})
}
