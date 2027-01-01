package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

const (
	replayPerson int64 = iota + 30
	replayAgent
	replayGuest
	replayOtherPerson
	replayOtherAgent
)

const sessionLeftRelay int64 = 20

const replayThreadID int64 = 100

var replayStart = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func replayMinute(minutes int) time.Time {
	return replayStart.Add(time.Duration(minutes) * time.Minute)
}

func replaySession(id, launchedBy int64, code string, level CognitiveLevel) RecordedSession {
	return RecordedSession{
		ID: id, Lineage: id, Agent: replayAgent, LaunchedBy: launchedBy, Code: code,
		StartedAt: replayMinute(-60), Level: level,
	}
}

func replayActor(session int64) RecordedActor {
	return RecordedActor{Agent: replayAgent, Session: session}
}

func recordedCrew(gestures ...RecordedGesture) RecordedActivity {
	activity := RecordedActivity{
		Since: replayStart, Until: replayMinute(600),
		Agents: []RecordedAgent{
			{ID: replayPerson, Account: ownerAccount, IsPerson: true}, {ID: replayAgent, Account: ownerAccount},
			{ID: replayGuest, IsGuest: true},
			{ID: replayOtherPerson, Account: 8, IsPerson: true}, {ID: replayOtherAgent, Account: 8},
		},
		Sessions: []RecordedSession{
			replaySession(sessionTop, 0, "aaaa1", CognitiveLevelExpert),
			replaySession(sessionLeft, sessionTop, "bbbb1", CognitiveLevelAdvanced),
			replaySession(sessionRight, sessionTop, "cccc1", CognitiveLevelAdvanced),
			replaySession(sessionLow, sessionLeft, "dddd1", CognitiveLevelStandard),
			replaySession(sessionHelper, sessionLeft, "eeee1", CognitiveLevelStandard),
			replaySession(sessionStranger, 0, "ffff1", CognitiveLevelStandard),
		},
		Gestures: gestures,
	}
	for _, gesture := range gestures {
		known := slices.ContainsFunc(activity.Threads, func(thread RecordedThread) bool { return thread.ID == gesture.Thread })
		if gesture.Thread != 0 && !known {
			activity.Threads = append(activity.Threads, RecordedThread{ID: gesture.Thread})
		}
	}
	return activity
}

func replaySeats(threads map[int64]PlanThreadKey) StructureReplayMapping {
	return StructureReplayMapping{
		Sessions: map[string]SeatKey{"aaaa1": "top", "bbbb1": "left", "cccc1": "right", "dddd1": "low"},
		Threads:  threads,
	}
}

func replayed(t *testing.T, activity RecordedActivity, mapping StructureReplayMapping) StructureReplayReport {
	t.Helper()
	report, refusal := ReplayStructure(workingCrew().Plan, mapping, activity)
	if refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
	return report
}

type countedAnswer struct {
	gesture StructureGestureKind
	verdict StructureVerdict
	ground  string
	count   int
}

func checkAnswers(t *testing.T, report StructureReplayReport, want ...countedAnswer) {
	t.Helper()
	var got []countedAnswer
	for _, answer := range report.Answers {
		got = append(got, countedAnswer{answer.Gesture, answer.Verdict, answer.Ground.String(), answer.Count})
	}
	if !slices.Equal(got, want) {
		t.Errorf("answers =\n%v\nwant\n%v", got, want)
	}
}

func replayOpening(minute int, thread, session int64, named ...RecordedActor) RecordedGesture {
	return RecordedGesture{
		At: replayMinute(minute), Kind: StructureGestureOpenThread, Thread: thread, By: replayActor(session),
		Named: append([]RecordedActor{replayActor(session)}, named...),
	}
}

func replayEntry(minute int, thread, inviting, invited int64) RecordedGesture {
	return RecordedGesture{
		At: replayMinute(minute), Kind: StructureGestureEnterThread, Thread: thread,
		By: replayActor(inviting), Target: replayActor(invited),
	}
}

func replayLaunch(minute int, launching, launched int64) RecordedGesture {
	return RecordedGesture{
		At: replayMinute(minute), Kind: StructureGestureLaunchSession, By: replayActor(launching), Target: replayActor(launched),
	}
}

func TestReplayCountsAnswersByConstraint(t *testing.T) {
	question := func(session int64) RecordedGesture {
		return RecordedGesture{
			At: replayMinute(30), Kind: StructureGestureQuestionOwner, By: replayActor(session),
			Target: RecordedActor{Agent: replayPerson},
		}
	}
	activity := recordedCrew(
		replayOpening(1, 101, sessionLeft, replayActor(sessionLow)), replayOpening(2, 102, sessionLeft),
		replayOpening(3, 103, sessionLeft), replayOpening(4, 104, sessionLeft),
		replayEntry(5, 101, sessionLeft, sessionRight), question(sessionTop), question(sessionLow),
	)
	report := replayed(t, activity, replaySeats(map[int64]PlanThreadKey{101: "task", 102: "task", 103: "task", 104: "task"}))
	checkAnswers(t, report,
		countedAnswer{StructureGestureOpenThread, sayNo, "seat opens_threads", 2},
		countedAnswer{StructureGestureQuestionOwner, sayNo, "seat questions_owner", 1},
		countedAnswer{StructureGestureEnterThread, askAgreement, "thread participants", 1},
		countedAnswer{StructureGestureOpenThread, sayYes, "", 2},
		countedAnswer{StructureGestureQuestionOwner, sayYes, "", 1},
	)
	examples := report.Answers[0].Examples
	if len(examples) != 2 || examples[0].Thread != 103 || !examples[0].At.Equal(replayMinute(3)) || examples[0].Why == "" {
		t.Errorf("examples = %+v, want those of threads 103 and 104", examples)
	}
}

func TestReplayKeepsAFewExamples(t *testing.T) {
	var gestures []RecordedGesture
	mapping := map[int64]PlanThreadKey{}
	for index := range StructureReplayExamplesMax + 2 {
		thread := replayThreadID + int64(index)
		gestures, mapping[thread] = append(gestures, replayOpening(index, thread, sessionRight)), ""
	}
	report := replayed(t, recordedCrew(gestures...), replaySeats(mapping))
	checkAnswers(t, report, countedAnswer{StructureGestureOpenThread, askAgreement, "seat opens_threads", StructureReplayExamplesMax + 2})
	if len(report.Answers[0].Examples) != StructureReplayExamplesMax {
		t.Errorf("%d examples, want %d", len(report.Answers[0].Examples), StructureReplayExamplesMax)
	}
}

func TestReplayListsUnclassifiedAndLiaisonThreadsApart(t *testing.T) {
	closing := RecordedGesture{At: replayMinute(-10), Kind: StructureGestureCloseThread, Thread: 104, By: replayActor(sessionLeft)}
	activity := recordedCrew(
		replayOpening(1, 101, sessionLeft), replayEntry(2, 101, sessionLeft, sessionRight), replayOpening(3, 102, sessionRight),
		replayOpening(4, 103, sessionStranger), replayOpening(-20, 104, sessionLeft), closing,
	)
	activity.Threads[slices.Index(activity.Threads, RecordedThread{ID: 102})].IsLiaison = true
	report := replayed(t, activity, replaySeats(nil))
	checkAnswers(t, report)
	unclassified := []StructureReplayThread{{Thread: 101, OpenedBy: "left", Gestures: 2}, {Thread: 103, Gestures: 1}}
	if !slices.Equal(report.Unclassified, unclassified) {
		t.Errorf("unclassified = %+v, want %+v", report.Unclassified, unclassified)
	}
	if liaison := []StructureReplayThread{{Thread: 102, OpenedBy: "right", Gestures: 1}}; !slices.Equal(report.Liaison, liaison) {
		t.Errorf("liaison = %+v, want %+v", report.Liaison, liaison)
	}
}

func TestReplayLeavesUnclassifiedThreadsOutOfTheLimits(t *testing.T) {
	activity := recordedCrew(
		replayOpening(1, 101, sessionLeft), replayOpening(2, 102, sessionLeft), replayOpening(3, 103, sessionLeft),
	)
	report := replayed(t, activity, replaySeats(map[int64]PlanThreadKey{103: "task"}))
	checkAnswers(t, report, countedAnswer{StructureGestureOpenThread, sayYes, "", 1})
}

func TestReplaySaysWhatItCannotJudge(t *testing.T) {
	gesture := func(kind StructureGestureKind, author RecordedActor) RecordedGesture {
		return RecordedGesture{At: replayMinute(5), Kind: kind, Thread: 101, By: author}
	}
	activity := recordedCrew(
		replayOpening(1, 101, sessionLeft),
		gesture(StructureGestureRenameThread, RecordedActor{}), gesture(StructureGestureRenameThread, RecordedActor{}),
		gesture(StructureGestureCloseThread, RecordedActor{Agent: replayAgent}),
		gesture(StructureGestureLeaveThread, replayActor(sessionLeft)),
	)
	activity.Gestures[3].At = replayMinute(4)
	activity.Sessions = append(activity.Sessions, replaySession(70, 0, "gggg1", CognitiveLevelStandard))
	activity.Gestures[3].By.Agent = replayOtherAgent
	report := replayed(t, activity, replaySeats(map[int64]PlanThreadKey{101: "task"}))
	checkAnswers(t, report, countedAnswer{StructureGestureOpenThread, sayYes, "", 1})
	want := []StructureReplayGap{
		{Gesture: StructureGestureCloseThread, Cause: StructureReplayAuthorUnknown, Count: 1},
		{Gesture: StructureGestureLeaveThread, Cause: StructureReplayTargetUnknown, Count: 1},
		{Gesture: StructureGestureRenameThread, Cause: StructureReplayAuthorUnknown, Count: 2},
	}
	if !slices.Equal(report.NotJudged, want) {
		t.Errorf("not judged = %+v, want %+v", report.NotJudged, want)
	}
}

func TestReplayFindsTheSessionOfAnAgentInTheThread(t *testing.T) {
	closing := RecordedGesture{
		At: replayMinute(5), Kind: StructureGestureCloseThread, Thread: 101, By: RecordedActor{Agent: replayAgent},
	}
	activity := recordedCrew(replayOpening(1, 101, sessionLeft), closing)
	report := replayed(t, activity, replaySeats(map[int64]PlanThreadKey{101: ""}))
	checkAnswers(t, report,
		countedAnswer{StructureGestureOpenThread, askAgreement, "seat opens_threads", 1},
		countedAnswer{StructureGestureCloseThread, sayYes, "", 1},
	)
}

func TestReplayFollowsTheRelaysOfOneSession(t *testing.T) {
	activity := recordedCrew(replayOpening(1, 101, sessionLeft), replayOpening(20, 102, sessionLeftRelay))
	ended := replayMinute(10)
	activity.Sessions[1].EndedAt = &ended
	relay := replaySession(sessionLeftRelay, 0, "bbbb2", CognitiveLevelAdvanced)
	relay.Lineage, relay.StartedAt = sessionLeft, ended
	activity.Sessions = append(activity.Sessions, relay)
	threads := map[int64]PlanThreadKey{101: "task", 102: "task"}
	report := replayed(t, activity, replaySeats(threads))
	checkAnswers(t, report, countedAnswer{StructureGestureOpenThread, sayYes, "", 2})

	split := replaySeats(threads)
	split.Sessions["bbbb2"] = "low"
	if _, refusal := ReplayStructure(workingCrew().Plan, split, activity); refusal == nil || !strings.Contains(refusal.Why, "another relay") {
		t.Errorf("two seats for one session: %+v", refusal)
	}
}

func TestReplayPlacesAHelperUnderTheSeatThatLaunchedIt(t *testing.T) {
	activity := recordedCrew(
		replayLaunch(-70, sessionLeft, sessionHelper), replayLaunch(5, sessionLeft, 71),
		RecordedGesture{
			At: replayMinute(6), Kind: StructureGestureQuestionOwner, By: replayActor(sessionHelper),
			Target: RecordedActor{Agent: replayPerson},
		},
	)
	launched := replaySession(71, sessionLeft, "hhhh1", CognitiveLevelStandard)
	launched.StartedAt = replayMinute(6)
	activity.Sessions = append(activity.Sessions, launched)
	report := replayed(t, activity, replaySeats(nil))
	checkAnswers(t, report,
		countedAnswer{StructureGestureLaunchSession, askAgreement, "seat place", 1},
		countedAnswer{StructureGestureQuestionOwner, askAgreement, "seat questions_owner", 1},
	)
	want := []StructureReplaySession{{Code: "eeee1", LaunchedBy: "left"}, {Code: "hhhh1", LaunchedBy: "left"}}
	if !slices.Equal(report.WithoutSeat, want) {
		t.Errorf("without a seat = %+v, want %+v", report.WithoutSeat, want)
	}
}

func TestReplayCountsASessionFromItsLaunchRequest(t *testing.T) {
	three := 3
	for _, tc := range []struct {
		name    string
		seat    SeatKey
		byOwner bool
		first   StructureVerdict
		ground  string
	}{
		{"held by", "low", false, sayYes, "seat held_by"},
		{"sessions under", "", false, askAgreement, "seat sessions_under"},
		{"launched by the owner", "low", true, "", "seat held_by"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, mapping := workingCrew().Plan, replaySeats(nil)
			plan.Seats[1].SessionsUnder = &three
			gestures := []RecordedGesture{replayLaunch(5, sessionLeft, 71), replayLaunch(6, sessionLeft, 72)}
			if tc.seat != "" {
				plan.Seats[1].SessionsUnder = nil
				mapping.Sessions["hhhh1"], mapping.Sessions["iiii1"] = tc.seat, tc.seat
			}
			early, late := replaySession(71, sessionLeft, "hhhh1", CognitiveLevelStandard), replaySession(72, sessionLeft, "iiii1", CognitiveLevelStandard)
			early.StartedAt, late.StartedAt = replayMinute(10), replayMinute(11)
			if tc.byOwner {
				early.LaunchedBy, early.AskedAt = 0, replayMinute(5)
				gestures = gestures[1:]
			}
			activity := recordedCrew(gestures...)
			activity.Sessions = append(activity.Sessions, early, late)
			report, refusal := ReplayStructure(plan, mapping, activity)
			if refusal != nil {
				t.Fatal(refusal.Why)
			}
			want := []countedAnswer{{StructureGestureLaunchSession, sayNo, tc.ground, 1}}
			if tc.first == askAgreement {
				want = append(want, countedAnswer{StructureGestureLaunchSession, tc.first, "seat place", 1})
			} else if tc.first != "" {
				want = append(want, countedAnswer{StructureGestureLaunchSession, tc.first, "", 1})
			}
			checkAnswers(t, report, want...)
		})
	}
}

func TestReplayFreesThePlaceOfASessionThatEndedThenResumed(t *testing.T) {
	for reason, keepsPlace := range map[SessionEndReason]bool{
		apiv3.SessionEndStopRequested: false, apiv3.SessionEndExpired: false,
		apiv3.SessionEndHandoff: true, apiv3.SessionEndHibernated: true,
	} {
		t.Run(string(reason), func(t *testing.T) {
			activity := recordedCrew(replayLaunch(20, sessionTop, 71))
			ended := replayMinute(10)
			activity.Sessions[2].EndedAt, activity.Sessions[2].EndReason = &ended, reason
			resumed := replaySession(72, 0, "cccc2", CognitiveLevelAdvanced)
			resumed.Lineage, resumed.StartedAt = sessionRight, replayMinute(30)
			launched := replaySession(71, sessionTop, "hhhh1", CognitiveLevelStandard)
			launched.StartedAt = replayMinute(21)
			activity.Sessions = append(activity.Sessions, resumed, launched)
			mapping := replaySeats(nil)
			mapping.Sessions["hhhh1"] = "right"
			want := countedAnswer{StructureGestureLaunchSession, sayYes, "", 1}
			if keepsPlace {
				want = countedAnswer{StructureGestureLaunchSession, sayNo, "seat held_by", 1}
			}
			checkAnswers(t, replayed(t, activity, mapping), want)

			lineages, thread := newReplayLineages(activity), &replayThread{}
			member := lineages.member(replayActor(sessionRight))
			isPresent := func(minute int) bool {
				return len(thread.asCrewThread(StructurePlan{}, lineages, replayMinute(minute)).Present) == 1
			}
			thread.enter(member, replayMinute(1))
			if got, want := []bool{isPresent(5), isPresent(20), isPresent(40)}, []bool{true, keepsPlace, keepsPlace}; !slices.Equal(got, want) {
				t.Errorf("present before, between and after = %v, want %v", got, want)
			}
			thread.enter(member, replayMinute(41))
			if !isPresent(45) {
				t.Error("a session that came back in is not present")
			}
		})
	}
}

func TestReplayCountsOneSessionWhileItIsRelayed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		hasRelay bool
		want     []int
	}{
		{"handed over", true, []int{1, 1, 1, 1}},
		{"ended then resumed", false, []int{1, 1, 0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			activity := recordedCrew()
			ended := replayMinute(10)
			left := &activity.Sessions[2]
			left.EndedAt, left.EndReason, left.HasRelay = &ended, apiv3.SessionEndSessionLeft, tc.hasRelay
			relay := replaySession(72, 0, "cccc2", CognitiveLevelAdvanced)
			relay.Lineage, relay.AskedAt, relay.StartedAt = sessionRight, replayMinute(20), replayMinute(30)
			if tc.hasRelay {
				relay.AskedAt = replayMinute(8)
			}
			activity.Sessions = append(activity.Sessions, relay)
			lineages := newReplayLineages(activity)
			if _, refusal := lineages.takeSeats(replaySeats(nil)); refusal != nil {
				t.Fatal(refusal.Why)
			}
			var held []int
			for _, minute := range []int{5, 9, 15, 35} {
				held = append(held, CrewSituation{Sessions: lineages.sessionsAt(replayMinute(minute), 0)}.heldBy("right"))
			}
			if !slices.Equal(held, tc.want) {
				t.Errorf("places held = %v, want %v", held, tc.want)
			}
			lineage := lineages.byID[sessionRight]
			if got := lineage.isStillPresent(replayMinute(1), replayMinute(35)); got != tc.hasRelay {
				t.Errorf("still present after the relay: %v, want %v", got, tc.hasRelay)
			}
		})
	}
}

func TestReplayNeverCountsAResumedSessionTwice(t *testing.T) {
	ended := replayMinute(10)
	before, after := replaySession(1, 0, "aaaa1", CognitiveLevelBasic), replaySession(2, 0, "aaaa2", CognitiveLevelBasic)
	before.EndedAt, before.EndReason = &ended, apiv3.SessionEndStopRequested
	after.AskedAt, after.StartedAt = replayMinute(8), replayMinute(12)
	periods := replayPeriods([]RecordedSession{before, after}, nil)
	if len(periods) != 2 || !periods[1].asked.Equal(ended) {
		t.Errorf("periods = %+v, want the second asked for at the end of the first", periods)
	}
}

func TestReplayJudgesTheLevelASessionRuns(t *testing.T) {
	plan := workingCrew().Plan
	plan.Seats[3].Levels.Highest = CognitiveLevelStandard
	launch := replayLaunch(5, sessionLeft, 71)
	launch.Level = CognitiveLevelStandard
	activity := recordedCrew(launch)
	launched := replaySession(71, sessionLeft, "hhhh1", CognitiveLevelExpert)
	launched.StartedAt = replayMinute(6)
	activity.Sessions = append(activity.Sessions, launched)
	mapping := replaySeats(nil)
	mapping.Sessions["hhhh1"] = "low"
	report, refusal := ReplayStructure(plan, mapping, activity)
	if refusal != nil {
		t.Fatal(refusal.Why)
	}
	checkAnswers(t, report, countedAnswer{StructureGestureLaunchSession, sayNo, "seat levels", 1})
}

func TestReplayKeepsTheLevelASessionChangedTo(t *testing.T) {
	change := func(minute int, level CognitiveLevel) RecordedGesture {
		return RecordedGesture{
			At: replayMinute(minute), Kind: StructureGestureChangeLevel, By: replayActor(sessionTop),
			Target: replayActor(sessionLeft), Level: level,
		}
	}
	activity := recordedCrew(
		change(-5, CognitiveLevelExpert), change(5, CognitiveLevelExpert),
		change(6, CognitiveLevelBasic), change(7, CognitiveLevelStandard),
	)
	report := replayed(t, activity, replaySeats(nil))
	checkAnswers(t, report,
		countedAnswer{StructureGestureChangeLevel, sayNo, "seat levels", 1},
		countedAnswer{StructureGestureChangeLevel, sayYes, "", 1},
	)
}

func TestReplayLeavesOutTheOwnerAndWhatOdeaDoes(t *testing.T) {
	entry := replayEntry(2, 101, sessionRight, sessionRight)
	entry.IsAutomatic = true
	byOwner := replayEntry(3, 101, 0, sessionTop)
	byOwner.By = RecordedActor{Agent: replayPerson}
	closing := RecordedGesture{At: replayMinute(4), Kind: StructureGestureCloseThread, Thread: 101, By: replayActor(sessionRight)}
	activity := recordedCrew(replayOpening(1, 101, sessionLeft), entry, byOwner, closing)
	report := replayed(t, activity, replaySeats(map[int64]PlanThreadKey{101: "visit"}))
	checkAnswers(t, report,
		countedAnswer{StructureGestureCloseThread, sayYes, "", 1}, countedAnswer{StructureGestureOpenThread, sayYes, "", 1},
	)
}

func TestReplayJudgesOnlyThePeriod(t *testing.T) {
	activity := recordedCrew(
		replayOpening(-2, 101, sessionLeft), replayOpening(-1, 102, sessionLeft), replayOpening(1, 103, sessionLeft),
		replayOpening(600, 104, sessionRight),
	)
	threads := map[int64]PlanThreadKey{101: "task", 102: "task", 103: "task", 104: "task"}
	report := replayed(t, activity, replaySeats(threads))
	checkAnswers(t, report, countedAnswer{StructureGestureOpenThread, sayNo, "seat opens_threads", 1})
}

func TestReplayMeasuresResponseTimesFromTheRequest(t *testing.T) {
	request := func(asked, answered int, from, to RecordedActor) RecordedRequest {
		recorded := RecordedRequest{Thread: 101, AskedAt: replayMinute(asked), By: from, Asked: to}
		if answered > 0 {
			at := replayMinute(answered)
			recorded.AnsweredAt = &at
		}
		return recorded
	}
	left, low, person := replayActor(sessionLeft), replayActor(sessionLow), RecordedActor{Agent: replayPerson}
	automatic := request(1, 2, left, low)
	automatic.IsAutomatic = true
	activity := recordedCrew(replayOpening(1, 101, sessionLeft))
	activity.Requests = []RecordedRequest{
		request(10, 15, left, low), request(20, 30, left, low), request(30, 90, left, low), request(40, 0, left, low),
		request(50, 700, left, low), request(-5, 5, left, low), automatic,
		request(60, 62, low, person), request(70, 71, replayActor(sessionStranger), low),
		request(80, 81, RecordedActor{Agent: replayOtherPerson}, low),
	}
	report := replayed(t, activity, replaySeats(nil))
	low1, left1 := CrewMember{Party: PlanPartySeat, Seat: "low"}, CrewMember{Party: PlanPartySeat, Seat: "left"}
	want := []StructureReplayResponse{
		{Asking: left1, Asked: low1, Requests: 5, Answered: 3, Median: 10 * time.Minute, Slow: 60 * time.Minute},
		{Asking: low1, Asked: CrewMember{Party: PlanPartyOwner}, Requests: 1, Answered: 1, Median: 2 * time.Minute, Slow: 2 * time.Minute},
	}
	if !slices.Equal(report.Responses, want) {
		t.Errorf("responses = %+v\nwant %+v", report.Responses, want)
	}
}

func TestReadStructureReplayMapping(t *testing.T) {
	plan := workingCrew().Plan
	mapping, refusal := ReadStructureReplayMapping([]byte(`{"sessions":{"aaaa1":"top"},"threads":{"101":"task","102":"owner","103":""}}`), plan)
	if refusal != nil || mapping.Sessions["aaaa1"] != "top" || mapping.Threads[102] != "owner" || len(mapping.Threads) != 3 {
		t.Fatalf("got %+v, %+v", mapping, refusal)
	}
	for text, why := range map[string]string{
		`{"sessions":`: "cannot be read",
		`{"sessions":{"aaaa1":"top"},"seats":{}}`:            "cannot be read",
		`{"sessions":{"aaaa1":"top"}} {}`:                    "something follows",
		`{"threads":{"101":"task"}}`:                         "no session a seat",
		`{"sessions":{"aaaa1":"roof"}}`:                      `"roof"`,
		`{"sessions":{"aaaa1":"top"},"threads":{"101":"x"}}`: "neither a thread nor a template",
	} {
		if _, refusal := ReadStructureReplayMapping([]byte(text), plan); refusal == nil || !strings.Contains(refusal.Why, why) {
			t.Errorf("%s: %+v, want %q", text, refusal, why)
		}
	}
}

func TestReplayRefusesAMappingThatDoesNotFitTheActivity(t *testing.T) {
	activity := recordedCrew(replayOpening(1, 101, sessionLeft))
	activity.Threads = append(activity.Threads, RecordedThread{ID: 102, IsLiaison: true})
	stranger := replaySession(80, 0, "zzzz1", CognitiveLevelStandard)
	stranger.Agent = replayOtherAgent
	activity.Sessions = append(activity.Sessions, stranger)
	for _, tc := range []struct {
		name    string
		session string
		thread  int64
		why     string
	}{
		{"an unknown session", "nobody", 101, "No session has the code"},
		{"a session of another person", "zzzz1", 101, "belongs to another person"},
		{"an unknown thread", "bbbb1", 999, "Thread 999 was not active"},
		{"a liaison thread", "bbbb1", 102, "opened by Odea"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapping := replaySeats(map[int64]PlanThreadKey{tc.thread: "task"})
			mapping.Sessions[tc.session] = "left"
			_, refusal := ReplayStructure(workingCrew().Plan, mapping, activity)
			if refusal == nil || !strings.Contains(refusal.Why, tc.why) {
				t.Errorf("got %+v, want %q", refusal, tc.why)
			}
		})
	}
}

func TestLevelRunBySession(t *testing.T) {
	choices := []LevelModelChoice{{Tool: "claude-code", LevelRank: ExpertRank, ModelID: "model-a"}}
	if level := LevelRunBySession("claude-code", "model-a", "", CognitiveLevelBasic, choices); level != CognitiveLevelExpert {
		t.Errorf("a chosen model runs at %q, want the level it was chosen for", level)
	}
	if level := LevelRunBySession("claude-code", "", "", CognitiveLevelBasic, choices); level != CognitiveLevelBasic {
		t.Errorf("without a model, the level is %q, want the one asked", level)
	}
}
