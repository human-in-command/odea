package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestManualPauseRefusesNewThreadsAndLaunchesButAllowsRepliesClosingAndHandoffs(t *testing.T) {
	crew := workingCrew()
	crew.PausedManually = true

	refused := []struct {
		name    string
		gesture StructureGesture
	}{
		{"open thread", StructureGesture{Kind: StructureGestureOpenThread, By: leftMember, Template: "task"}},
		{"launch in seat", StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Target: seatMember("low", 0), Level: CognitiveLevelStandard}},
		{"launch in absent seat still blocked on manual pause", StructureGesture{Kind: StructureGestureLaunchSession, By: leftMember, Target: seatMember("right", 0), Level: CognitiveLevelAdvanced}},
		{"reopen thread", StructureGesture{Kind: StructureGestureReopenThread, By: leftMember, Thread: openedThread("task")}},
		{"wake other seat", StructureGesture{Kind: StructureGestureWake, By: leftMember, Target: lowMember, Thread: openedThread("task", lowMember)}},
	}
	for _, tc := range refused {
		ans := JudgeStructureGesture(crew, tc.gesture)
		if ans.Verdict != StructureVerdictNo || ans.Reason != StructureReasonCrewPaused {
			t.Errorf("%s: got %+v, want crew_paused refusal", tc.name, ans)
		}
		if !strings.Contains(ans.Why, "The crew is paused. Nothing new starts.") {
			t.Errorf("%s: why = %q, want manual pause wording", tc.name, ans.Why)
		}
	}

	alone := openedThread("")
	alone.Present = append(alone.Present, ownerMember)
	allowed := []struct {
		name    string
		gesture StructureGesture
	}{
		{"reply", StructureGesture{Kind: StructureGestureReply, By: leftMember, Thread: openedThread("task")}},
		{"close thread", StructureGesture{Kind: StructureGestureCloseThread, By: leftMember, Thread: openedThread("")}},
		{"alert above", StructureGesture{Kind: StructureGestureAlertAbove, By: lowMember, Target: leftMember, Thread: openedThread("task")}},
		{"question owner", StructureGesture{Kind: StructureGestureQuestionOwner, By: topMember, Thread: openedThread("task")}},
		{"handoff level change", StructureGesture{Kind: StructureGestureChangeLevel, By: leftMember, Target: leftMember, Level: CognitiveLevelAdvanced}},
		{"self wakeup", StructureGesture{Kind: StructureGestureWake, By: leftMember, Thread: alone}},
		{"owner action", StructureGesture{Kind: StructureGestureOpenThread, By: ownerMember, Named: []CrewMember{leftMember}}},
	}
	for _, tc := range allowed {
		ans := JudgeStructureGesture(crew, tc.gesture)
		if ans.Verdict != StructureVerdictYes {
			t.Errorf("%s: got %+v, want allowed during manual pause", tc.name, ans)
		}
	}
}

func TestLacksIgnoresLiftedAbsences(t *testing.T) {
	crew := workingCrew()
	crew.Absences = []CrewAbsence{{Seat: "right", PauseLifted: true}, {Seat: "low", PauseLifted: false}}
	if crew.lacks("right") {
		t.Fatal("lifted absence must not satisfy lacks()")
	}
	if !crew.lacks("low") {
		t.Fatal("unlifted absence must satisfy lacks()")
	}
}

func TestFollowRequestSuspendsRemindersAndEscalationsWhilePaused(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead", Name: "Lead", AnswerWithin: PlanDuration(time.Hour)},
			{Key: "dev", Name: "Dev", Above: "lead", AnswerWithin: PlanDuration(time.Hour)},
		},
	}
	work := CrewWork{
		CrewID: 7,
		Mode:   CrewBlocks,
		Situation: CrewSituation{
			Plan:           plan,
			PausedManually: true,
			Sessions: []CrewSession{
				{Lineage: 1, Seat: "lead", CanAnswer: true},
				{Lineage: 2, Seat: "dev", CanAnswer: true},
			},
		},
	}
	overdue := AwaitedRequest{
		Request: RequestFollowupRequest{MessageID: 10, ThreadID: 3, PostedAt: now.Add(-3 * time.Hour)},
		Wait:    SeatWait{Seat: "dev", AskedAt: now.Add(-3 * time.Hour)},
		Holder:  GestureActor{Lineage: 2, Hold: SeatHold{CrewID: 7, Seat: "dev"}},
	}
	if got := work.FollowRequest(overdue, nil, now); got.Step != SeatWaitNothing {
		t.Fatalf("paused FollowRequest = %+v, want SeatWaitNothing", got)
	}
	gone := overdue
	gone.IsHolderGone = true
	if got := work.FollowRequest(gone, nil, now); got.Step != SeatWaitMoveUp || got.Cause != RequestMoveSessionEnded {
		t.Fatalf("paused IsHolderGone FollowRequest = %+v, want session_ended move-up", got)
	}
}

func TestEvaluateCrewLevelAbsencesLifecycle(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead", Levels: SeatLevels{Highest: CognitiveLevelExpert}},
			{Key: "expert", Levels: SeatLevels{Lowest: CognitiveLevelExpert, Highest: CognitiveLevelExpert}},
			{Key: "reviewer", Levels: SeatLevels{Lowest: CognitiveLevelAdvanced, Highest: CognitiveLevelExpert}},
		},
	}
	leadHeld := []CrewSession{{Lineage: 1, Seat: "lead", CanAnswer: true}}
	onlyStandard := map[CognitiveLevel]bool{CognitiveLevelStandard: true}
	withAll := map[CognitiveLevel]bool{CognitiveLevelStandard: true, CognitiveLevelAdvanced: true, CognitiveLevelExpert: true}

	if diff := EvaluateCrewLevelAbsences(plan, leadHeld, nil, nil, now); !diff.IsEmpty() {
		t.Fatalf("nil availableLevels must not change absences, got %+v", diff)
	}

	diffNoMin := EvaluateCrewLevelAbsences(plan, nil, map[CognitiveLevel]bool{}, []CrewAbsence{{Seat: "lead", AbsentSince: now}}, now)
	if !slices.Equal(diffNoMin.Remove, []SeatKey{"lead"}) {
		t.Fatalf("seat without minimum must remove stale absence, got %+v", diffNoMin)
	}

	diff := EvaluateCrewLevelAbsences(plan, leadHeld, onlyStandard, nil, now)
	if len(diff.Upsert) != 2 || len(diff.NewlyAlerted) != 2 || diff.ResumesAuto {
		t.Fatalf("initial absence diff = %+v, want 2 upserts and 2 alerts", diff)
	}
	if diff.Upsert[0].AlertedAt != nil {
		t.Fatalf("initial upsert must leave AlertedAt nil until alert is posted: %+v", diff.Upsert[0])
	}
	current := ApplyCrewPauseDiff(nil, diff, diff.NewlyAlerted, &now)

	diff2 := EvaluateCrewLevelAbsences(plan, leadHeld, onlyStandard, current, now.Add(time.Minute))
	if !diff2.IsEmpty() || len(diff2.NewlyAlerted) != 0 {
		t.Fatalf("steady alerted absence must not re-alert: %+v", diff2)
	}

	liftedAt := now.Add(2 * time.Minute)
	current[0].PauseLifted, current[0].LiftedAt = true, &liftedAt
	current[1].PauseLifted, current[1].LiftedAt = true, &liftedAt

	diffLifted := EvaluateCrewLevelAbsences(plan, leadHeld, onlyStandard, current, now.Add(3*time.Minute))
	if !diffLifted.IsEmpty() || len(diffLifted.NewlyAlerted) != 0 {
		t.Fatalf("lifted absence while still empty must not re-pause: %+v", diffLifted)
	}

	diffFlicker := EvaluateCrewLevelAbsences(plan, leadHeld, withAll, current, now.Add(4*time.Minute))
	if !diffFlicker.IsEmpty() {
		t.Fatalf("lifted absence while still empty stays lifted on transient availability: %+v", diffFlicker)
	}

	expertFilled := append(slices.Clone(leadHeld), CrewSession{Lineage: 2, Seat: "expert", CanAnswer: true})
	diffFilled := EvaluateCrewLevelAbsences(plan, expertFilled, onlyStandard, current, now.Add(5*time.Minute))
	if !slices.Equal(diffFilled.Remove, []SeatKey{"expert"}) {
		t.Fatalf("filling expert seat must clear lifted absence via Remove, got %+v", diffFilled)
	}

	afterFilled := []CrewAbsence{current[1]}
	diffLostAgain := EvaluateCrewLevelAbsences(plan, leadHeld, onlyStandard, afterFilled, now.Add(6*time.Minute))
	if len(diffLostAgain.Upsert) != 1 || diffLostAgain.Upsert[0].Seat != "expert" || diffLostAgain.Upsert[0].PauseLifted || !slices.Equal(diffLostAgain.NewlyAlerted, []SeatKey{"expert"}) {
		t.Fatalf("seat filled then lost again must auto-pause and alert once, got %+v", diffLostAgain)
	}

	diffResume := EvaluateCrewLevelAbsences(plan, leadHeld, withAll, []CrewAbsence{diffLostAgain.Upsert[0]}, now.Add(7*time.Minute))
	if !diffResume.ResumesAuto || !slices.Equal(diffResume.RemoveIfUnlifted, []SeatKey{"expert"}) || len(diffResume.Remove) != 0 {
		t.Fatalf("available model must auto-resume unlifted absence via RemoveIfUnlifted, got %+v", diffResume)
	}
}

func TestCrewAndWakeupPauseAuthority(t *testing.T) {
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "top"},
			{Key: "lead", Above: "top"},
			{Key: "dev", Above: "lead"},
			{Key: "qa", Above: "top"},
		},
	}
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	crew := Crew{ID: 10, Mode: CrewBlocks}
	observingCrew := Crew{ID: 10, Mode: CrewObserves}
	crewPausedByOwner := Crew{ID: 10, Mode: CrewBlocks, PausedAt: &now, PausedBySeat: ""}
	crewPausedByTop := Crew{ID: 10, Mode: CrewBlocks, PausedAt: &now, PausedBySeat: "top"}

	if ref := CheckCrewPauseAuthority(StructureCaller{IsOwner: true}, plan, observingCrew, false, false); ref == nil {
		t.Fatal("owner must not pause an observing crew")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "top"}, plan, observingCrew, false, false); ref == nil {
		t.Fatal("top seat must not pause an observing crew")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{IsOwner: true}, plan, crewPausedByOwner, true, true); ref != nil {
		t.Fatalf("owner lift auto-pause refused: %v", ref)
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "top"}, plan, crew, false, false); ref != nil {
		t.Fatalf("top seat manual pause refused: %v", ref)
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "top"}, plan, crewPausedByTop, true, false); ref != nil {
		t.Fatalf("top seat resume own pause refused: %v", ref)
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "top"}, plan, crewPausedByOwner, true, false); ref == nil {
		t.Fatal("top seat must not resume crew paused by owner")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "lead"}, plan, crew, false, false); ref == nil {
		t.Fatal("intermediate seat must not pause entire crew")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "top"}, plan, crew, true, true); ref == nil {
		t.Fatal("agent must not lift auto-pause on missing required level")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 10, Seat: "dev"}, plan, crew, false, false); ref == nil {
		t.Fatal("leaf seat must not pause crew")
	}
	if ref := CheckCrewPauseAuthority(StructureCaller{CrewID: 99, Seat: "top"}, plan, crew, false, false); ref == nil {
		t.Fatal("other crew seat must not pause crew")
	}

	owner := Actor{Kind: ActorOperator, UserID: 7}
	otherOp := Actor{Kind: ActorOperator, UserID: 9}
	gateway := Actor{Kind: ActorGateway, UserID: 7}
	agent := Actor{Kind: ActorSession, UserID: 7, SessionID: 42}

	assertNeutralRefusal := func(name string, ref *Refusal) {
		t.Helper()
		if ref == nil {
			t.Fatalf("%s: expected refusal, got nil", name)
		}
		lower := strings.ToLower(ref.Why + " " + ref.WhatToDo)
		if strings.Contains(lower, "seat") || strings.Contains(lower, "crew") {
			t.Fatalf("%s: refusal leaked structure words: %q / %q", name, ref.Why, ref.WhatToDo)
		}
	}

	if ref := CheckWakeupPauseAuthority(owner, 7, true, StructureCaller{}, plan, 10, []SeatKey{"dev"}, false, false, ""); ref != nil {
		t.Fatalf("owner wakeup pause refused: %v", ref)
	}
	if ref := CheckWakeupPauseAuthority(otherOp, 0, false, StructureCaller{}, StructurePlan{}, 0, nil, false, false, ""); ref != nil {
		t.Fatalf("operator on unstructured team thread refused: %v", ref)
	}
	assertNeutralRefusal("multi-owner structured team thread operator", CheckWakeupPauseAuthority(otherOp, 0, true, StructureCaller{}, StructurePlan{}, 0, nil, false, false, ""))
	assertNeutralRefusal("non-owner operator", CheckWakeupPauseAuthority(otherOp, 7, true, StructureCaller{}, plan, 10, []SeatKey{"dev"}, false, false, ""))
	assertNeutralRefusal("gateway actor", CheckWakeupPauseAuthority(gateway, 7, true, StructureCaller{}, plan, 10, []SeatKey{"dev"}, false, false, ""))
	assertNeutralRefusal("liaison session", CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "top", IsLiaison: true}, plan, 10, []SeatKey{"dev"}, false, false, ""))
	assertNeutralRefusal("session outside crew", CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 99, Seat: "top"}, plan, 10, []SeatKey{"dev"}, false, false, ""))
	assertNeutralRefusal("thread without structure", CheckWakeupPauseAuthority(agent, 7, false, StructureCaller{CrewID: 10, Seat: "top"}, plan, 0, nil, false, false, ""))

	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"dev"}, false, false, ""); ref != nil {
		t.Fatalf("seat strictly above target refused: %v", ref)
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"lead", "dev"}, false, false, ""); ref != nil {
		t.Fatalf("seat strictly above subordinate in shared thread refused: %v", ref)
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"lead", "dev", "qa"}, false, false, ""); ref == nil {
		t.Fatal("seat must not pause shared thread that also includes a sibling")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"lead", "top"}, false, false, ""); ref == nil {
		t.Fatal("seat must not pause shared thread that also includes its superior")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"qa"}, false, false, ""); ref == nil {
		t.Fatal("sibling seat must not pause qa wakeup")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"top"}, false, false, ""); ref == nil {
		t.Fatal("intermediate seat must not pause superior wakeup")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, nil, false, false, ""); ref == nil {
		t.Fatal("intermediate seat must not pause wakeup with empty targets")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "top"}, plan, 10, nil, false, false, ""); ref != nil {
		t.Fatalf("top seat on empty targets refused: %v", ref)
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "top"}, plan, 10, []SeatKey{"top"}, false, false, ""); ref == nil {
		t.Fatal("top seat must not pause wakeup targeting itself")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"dev"}, true, true, ""); ref == nil {
		t.Fatal("agent must not resume wakeup paused by owner")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "lead"}, plan, 10, []SeatKey{"dev"}, true, true, "top"); ref == nil {
		t.Fatal("intermediate seat must not resume wakeup paused by superior")
	}
	if ref := CheckWakeupPauseAuthority(agent, 7, true, StructureCaller{CrewID: 10, Seat: "top"}, plan, 10, []SeatKey{"dev"}, true, true, "lead"); ref != nil {
		t.Fatalf("superior seat must be allowed to resume wakeup paused by subordinate: %v", ref)
	}
}

func TestCrewAttentionIncludesUnliftedPausedSeatsOnlyInBlockMode(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	absentAt := now.Add(-15 * time.Minute)
	facts := AttentionFacts{
		Crew:  Crew{ID: 4, Name: "Core", Mode: CrewBlocks},
		Plan:  StructurePlan{Seats: []Seat{{Key: "expert"}, {Key: "reviewer"}}},
		Holds: []SeatHold{{Seat: "expert"}, {Seat: "reviewer"}},
		Work: CrewWork{
			Situation: CrewSituation{
				Absences: []CrewAbsence{
					{Seat: "expert", AbsentSince: absentAt, PauseLifted: false},
					{Seat: "reviewer", AbsentSince: absentAt, PauseLifted: true},
				},
			},
		},
	}
	got := facts.Attention(now)
	if len(got) != 1 || got[0].Kind != AttentionCrewPaused || got[0].NextStep != AttentionLiftPause || got[0].Seat != "expert" || !got[0].Since.Equal(absentAt) {
		t.Fatalf("Attention = %+v, want 1 crew_paused with lift_pause on expert", got)
	}
	facts.Crew.Mode = CrewObserves
	if gotObs := facts.Attention(now); len(gotObs) != 0 {
		t.Fatalf("observe mode Attention = %+v, want empty", gotObs)
	}
}
