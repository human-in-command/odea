package domain

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestValidateWakeupTargets(t *testing.T) {
	seats, self, ref := ValidateWakeupTargets([]string{" desk ", "billing", "desk"}, false)
	if ref != nil || self || !slices.Equal(seats, []SeatKey{"desk", "billing"}) {
		t.Fatalf("got seats=%v self=%v ref=%v", seats, self, ref)
	}
	if _, _, ref := ValidateWakeupTargets([]string{"desk"}, true); ref == nil {
		t.Fatal("expected refusal when combining seats and self")
	}
	if _, _, ref := ValidateWakeupTargets([]string{"  "}, false); ref == nil {
		t.Fatal("expected refusal for empty seat key")
	}
	plan := StructurePlan{
		Seats: []Seat{{Key: "desk"}, {Key: "billing"}, {Key: "other"}},
		Threads: []PlanThread{{
			Key: "daily",
			Participants: []PlanParticipant{
				{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent},
				{Party: PlanPartySeat, Seat: "billing", Entry: PlanParticipantMayEnter},
			},
		}},
		Templates: []PlanThread{{
			Key: "case",
			Participants: []PlanParticipant{
				{Party: PlanPartySeat, Seat: "billing", Entry: PlanParticipantPresent},
			},
		}},
	}
	daily := CrewThreadOrigin{Kind: StructureObjectThread, Key: "daily", IsKept: true}
	if ref := ValidateWakeupSeatsInThreadPlan([]SeatKey{"desk", "billing"}, daily, plan); ref != nil {
		t.Fatalf("unexpected refusal for participating seats: %v", ref)
	}
	ref = ValidateWakeupSeatsInThreadPlan([]SeatKey{"other"}, daily, plan)
	if ref == nil || ref.WhatToDo != "Choose from the seats participating in this thread: desk, billing." {
		t.Fatalf("got refusal=%v, want participating seats listed", ref)
	}
	tpl := CrewThreadOrigin{Kind: StructureObjectTemplate, Key: "case"}
	if ref := ValidateWakeupSeatsInThreadPlan([]SeatKey{"billing"}, tpl, plan); ref != nil {
		t.Fatalf("unexpected refusal for template seat: %v", ref)
	}
	ref = ValidateWakeupSeatsInThreadPlan([]SeatKey{"desk"}, tpl, plan)
	if ref == nil || ref.WhatToDo != "Choose from the seats participating in this thread: billing." {
		t.Fatalf("template got refusal=%v, want billing listed", ref)
	}
}

func TestWakeEventReachesLineage(t *testing.T) {
	untargeted, err := json.Marshal(WakeEvent{What: WakeWhatOccurrence, Text: "ping"})
	if err != nil {
		t.Fatal(err)
	}
	if !WakeReaches(string(EventKindWake), untargeted, 42) {
		t.Fatal("untargeted wakeup must reach any lineage")
	}

	targeted, err := json.Marshal(WakeEvent{What: WakeWhatOccurrence, Seats: []SeatKey{"desk"}, TargetLineages: []int64{10, 20}, Text: "ping"})
	if err != nil {
		t.Fatal(err)
	}
	if !WakeReaches(string(EventKindWake), targeted, 10) || WakeReaches(string(EventKindWake), targeted, 99) {
		t.Fatal("targeted wakeup must reach only listed lineages")
	}

	emptySeat, err := json.Marshal(WakeEvent{What: WakeWhatOccurrence, Seats: []SeatKey{"desk"}, Text: "ping"})
	if err != nil {
		t.Fatal(err)
	}
	if WakeReaches(string(EventKindWake), emptySeat, 10) {
		t.Fatal("empty targeted seat wakeup must reach no one")
	}

	factsTargeted := QuietMessageFacts{IsSystem: true, Event: string(EventKindWake), EventData: targeted, SessionLineageID: 99}
	if factsTargeted.CallsParticipant() {
		t.Fatal("quiet participant outside target lineage must not be called")
	}
	factsTargeted.SessionLineageID = 20
	if !factsTargeted.CallsParticipant() {
		t.Fatal("quiet participant in target lineage must be called")
	}
}

func TestScheduleAndSettlePlanWakeups(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	planWakeups := []PlanWakeup{
		{Every: PlanDuration(2 * time.Hour), Seats: []SeatKey{"desk"}, Text: "Check queue"},
		{Days: []PlanWeekday{PlanMonday, PlanThursday}, At: "09:00", Seats: []SeatKey{"billing"}, Text: "Weekly bill"},
	}

	w0 := ScheduleStandingPlanWakeup(7, 100, planWakeups[0], now, time.UTC)
	if w0.EndsAt != nil || w0.IntervalSeconds == nil || *w0.IntervalSeconds != 7200 {
		t.Fatalf("w0 = %+v", w0)
	}
	if !w0.FirstFireAt.Equal(now.Add(2*time.Hour)) || !slices.Equal(w0.TargetSeats, []SeatKey{"desk"}) {
		t.Fatalf("w0 timing/seats = %+v", w0)
	}

	w1 := ScheduleStandingPlanWakeup(7, 100, planWakeups[1], now, time.UTC)
	wantMon := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	if w1.EndsAt != nil || w1.Days != "1,4" || !w1.FirstFireAt.Equal(wantMon) {
		t.Fatalf("w1 = %+v", w1)
	}

	existing := []ActivePlanWakeup{
		{ID: 1, Body: "Check queue", FirstFireAt: w0.FirstFireAt, IntervalSeconds: w0.IntervalSeconds, Seats: []SeatKey{"desk"}},
		{ID: 2, Body: "Weekly bill", FirstFireAt: w1.FirstFireAt, Days: "1,4", Seats: []SeatKey{"billing"}},
		{ID: 3, Body: "Old check", FirstFireAt: w0.FirstFireAt, IntervalSeconds: w0.IntervalSeconds, Seats: []SeatKey{"desk"}},
	}
	nextDesired := []PlanWakeup{
		planWakeups[0],
		{Days: []PlanWeekday{PlanMonday, PlanThursday}, At: "09:00", Seats: []SeatKey{"desk", "billing"}, Text: "Weekly bill"},
	}
	change := SettlePlanWakeups(7, 100, existing, nextDesired, now, time.UTC)
	if !slices.Equal(change.KeepIDs, []int64{1}) || !slices.Equal(change.StopIDs, []int64{2, 3}) || len(change.Create) != 1 {
		t.Fatalf("change = %+v", change)
	}
	if !slices.Equal(change.Create[0].TargetSeats, []SeatKey{"desk", "billing"}) {
		t.Fatalf("created seats = %v", change.Create[0].TargetSeats)
	}
}

func TestScheduleTemplatePlanWakeup(t *testing.T) {
	openedAt := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	afterW := ScheduleTemplatePlanWakeup(7, 200, PlanWakeup{
		After: PlanDuration(24 * time.Hour),
		Seats: []SeatKey{"billing"},
		Text:  "Still open?",
	}, openedAt, openedAt)
	wantFire := openedAt.Add(24 * time.Hour)
	if afterW.EndsAt == nil || !afterW.EndsAt.Equal(wantFire) || !afterW.FirstFireAt.Equal(wantFire) {
		t.Fatalf("afterW = %+v", afterW)
	}

	everyW := ScheduleTemplatePlanWakeup(7, 200, PlanWakeup{
		Every: PlanDuration(30 * time.Minute),
		Seats: []SeatKey{"desk"},
		Text:  "Follow up",
	}, openedAt, openedAt)
	if everyW.EndsAt != nil || everyW.NextFireAt == nil || !everyW.NextFireAt.Equal(openedAt.Add(30*time.Minute)) {
		t.Fatalf("everyW = %+v", everyW)
	}
}

func TestCrewWorkObserveTargetedWake(t *testing.T) {
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead"},
			{Key: "desk", Above: "lead"},
			{Key: "billing", Above: "lead"},
		},
		Threads: []PlanThread{
			{Key: "daily", Name: "Daily", Participants: []PlanParticipant{
				{Party: PlanPartyOwner},
				{Party: PlanPartySeat, Seat: "lead"},
				{Party: PlanPartySeat, Seat: "desk"},
			}},
		},
	}
	work := CrewWork{CrewID: 7, StructureID: 1, Version: 1, Situation: CrewSituation{Owner: 1, Plan: plan}}
	deskActor := RecordedActor{Agent: 10, Session: 100}
	around := GestureSurroundings{
		Asked:   []GestureActor{{Asked: deskActor, Session: 100, Lineage: 50, Hold: SeatHold{CrewID: 7, Seat: "desk"}}},
		Present: []GestureActor{{Asked: deskActor, Session: 100, Lineage: 50, Hold: SeatHold{CrewID: 7, Seat: "desk"}}},
		Origin:  CrewThreadOrigin{ThreadID: 9, CrewID: 7, Kind: StructureObjectThread, Key: "daily", End: PlanThreadEnd{Kind: PlanThreadEndsNever}},
	}

	obsSelf := work.Observe(AskedGesture{Kind: StructureGestureWake, Thread: 9, By: deskActor, Self: true}, around)
	if len(obsSelf) != 1 || obsSelf[0].Verdict != StructureVerdictYes || obsSelf[0].Reason != StructureReasonForeseen {
		t.Fatalf("self obs = %+v", obsSelf)
	}

	obsLead := work.Observe(AskedGesture{Kind: StructureGestureWake, Thread: 9, By: deskActor, TargetSeats: []SeatKey{"lead"}}, around)
	if len(obsLead) != 1 || obsLead[0].Verdict != StructureVerdictYes || obsLead[0].Reason != StructureReasonForeseen {
		t.Fatalf("shared seat obs = %+v", obsLead)
	}

	obsBilling := work.Observe(AskedGesture{Kind: StructureGestureWake, Thread: 9, By: deskActor, TargetSeats: []SeatKey{"billing"}}, around)
	if len(obsBilling) != 1 || obsBilling[0].Verdict == StructureVerdictYes {
		t.Fatalf("unshared seat obs = %+v, want not allowed", obsBilling)
	}
}
