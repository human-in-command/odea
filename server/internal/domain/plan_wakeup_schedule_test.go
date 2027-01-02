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

	_, targeted, err := EncodeStoredWake(WakeEvent{HasNumber: true, Number: 1, Seats: []SeatKey{"desk"}, Text: "ping", What: WakeWhatOccurrence}, []int64{10, 20})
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

	firstWakeup := ScheduleStandingPlanWakeup(7, 100, "Shop", planWakeups[0], now, time.UTC)
	if firstWakeup.EndsAt != nil || firstWakeup.IntervalSeconds == nil || *firstWakeup.IntervalSeconds != 7200 {
		t.Fatalf("firstWakeup = %+v", firstWakeup)
	}
	if !firstWakeup.FirstFireAt.Equal(now.Add(2*time.Hour)) || !slices.Equal(firstWakeup.TargetSeats, []SeatKey{"desk"}) {
		t.Fatalf("firstWakeup timing/seats = %+v", firstWakeup)
	}

	secondWakeup := ScheduleStandingPlanWakeup(7, 100, "Shop", planWakeups[1], now, time.UTC)
	wantMon := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	if secondWakeup.EndsAt != nil || secondWakeup.Days != "1,4" || !secondWakeup.FirstFireAt.Equal(wantMon) {
		t.Fatalf("secondWakeup = %+v", secondWakeup)
	}

	existing := []PlanWakeupRecord{
		{ID: 1, Body: "Check queue", FirstFireAt: firstWakeup.FirstFireAt, IntervalSeconds: firstWakeup.IntervalSeconds, Seats: []SeatKey{"desk"}, State: WakeupStateActive},
		{ID: 2, Body: "Weekly bill", FirstFireAt: secondWakeup.FirstFireAt, Days: "1,4", Seats: []SeatKey{"billing"}, State: WakeupStateActive},
		{ID: 3, Body: "Old check", FirstFireAt: firstWakeup.FirstFireAt, IntervalSeconds: firstWakeup.IntervalSeconds, Seats: []SeatKey{"desk"}, State: WakeupStateActive},
	}
	nextDesired := []PlanWakeup{
		planWakeups[0],
		{Days: []PlanWeekday{PlanMonday, PlanThursday}, At: "09:00", Seats: []SeatKey{"desk", "billing"}, Text: "Weekly bill"},
	}
	change := SettlePlanWakeups(7, 100, "Shop", existing, planWakeups, nextDesired, now, time.UTC)
	if !slices.Equal(change.KeepIDs, []int64{1}) || !slices.Equal(change.StopIDs, []int64{2, 3}) || len(change.Create) != 1 {
		t.Fatalf("change = %+v", change)
	}
	if !slices.Equal(change.Create[0].TargetSeats, []SeatKey{"desk", "billing"}) {
		t.Fatalf("created seats = %v", change.Create[0].TargetSeats)
	}
}

func TestSettlePlanWakeupsFillsAndComparesCrewName(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	planWakeup := PlanWakeup{Every: PlanDuration(2 * time.Hour), Seats: []SeatKey{"desk"}, Text: "Check {name} queue"}
	sched := ScheduleStandingPlanWakeup(7, 100, "Shop", planWakeup, now, time.UTC)
	if sched.Body != "Check Shop queue" {
		t.Fatalf("scheduled body = %q, want filled crew name", sched.Body)
	}
	existing := []PlanWakeupRecord{
		{ID: 1, Body: "Check Shop queue", FirstFireAt: sched.FirstFireAt, IntervalSeconds: sched.IntervalSeconds, Seats: []SeatKey{"desk"}, State: WakeupStateActive},
	}
	ch := SettlePlanWakeups(7, 100, "Shop", existing, []PlanWakeup{planWakeup}, []PlanWakeup{planWakeup}, now, time.UTC)
	if !slices.Equal(ch.KeepIDs, []int64{1}) || len(ch.StopIDs) != 0 || len(ch.Create) != 0 {
		t.Fatalf("filled {name} wakeup should be kept unchanged: %+v", ch)
	}
}

func TestSettlePlanWakeupsKeepsWithdrawnUntilChanged(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	wCheck := PlanWakeup{Every: PlanDuration(2 * time.Hour), Seats: []SeatKey{"desk"}, Text: "Check queue"}
	wBill := PlanWakeup{Days: []PlanWeekday{PlanMonday}, At: "09:00", Seats: []SeatKey{"billing"}, Text: "Weekly bill"}
	checkSched := ScheduleStandingPlanWakeup(7, 100, "Shop", wCheck, now, time.UTC)
	billSched := ScheduleStandingPlanWakeup(7, 100, "Shop", wBill, now, time.UTC)

	existing := []PlanWakeupRecord{
		{ID: 12, Body: "Check queue", FirstFireAt: checkSched.FirstFireAt, IntervalSeconds: checkSched.IntervalSeconds, Seats: []SeatKey{"desk"}, State: WakeupStateWithdrawn},
		{ID: 11, Body: "Weekly bill", FirstFireAt: billSched.FirstFireAt, Days: "1", Seats: []SeatKey{"billing"}, State: WakeupStateStopped},
		{ID: 10, Body: "Check queue", FirstFireAt: checkSched.FirstFireAt, IntervalSeconds: checkSched.IntervalSeconds, Seats: []SeatKey{"desk"}, State: WakeupStateStopped},
	}

	reopen := SettlePlanWakeups(7, 100, "Shop", existing, []PlanWakeup{wCheck, wBill}, []PlanWakeup{wCheck, wBill}, now, time.UTC)
	if len(reopen.Create) != 1 || reopen.Create[0].Body != "Weekly bill" {
		t.Fatalf("unchanged/reopen create = %+v, want only stopped Weekly bill", reopen.Create)
	}

	changedTime := wCheck
	changedTime.Every = PlanDuration(time.Hour)
	changedText := wCheck
	changedText.Text = "Check queue now"
	changedSeats := wCheck
	changedSeats.Seats = []SeatKey{"desk", "billing"}
	for name, next := range map[string]PlanWakeup{
		"time":  changedTime,
		"text":  changedText,
		"seats": changedSeats,
	} {
		ch := SettlePlanWakeups(7, 100, "Shop", existing, []PlanWakeup{wCheck}, []PlanWakeup{next}, now, time.UTC)
		if len(ch.Create) != 1 || ch.Create[0].Body != next.Text {
			t.Fatalf("%s change: create = %+v, want recreated %q", name, ch.Create, next.Text)
		}
	}

	readded := SettlePlanWakeups(7, 100, "Shop", existing, nil, []PlanWakeup{wCheck}, now, time.UTC)
	if len(readded.Create) != 1 || readded.Create[0].Body != "Check queue" {
		t.Fatalf("re-added wakeup create = %+v, want Check queue", readded.Create)
	}
}

func TestTransferPlanWakeupsKeepsTheirOwnPause(t *testing.T) {
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	pausedAt, overdue := now.Add(-2*time.Hour), now.Add(-time.Hour)
	var desired []PlanWakeup
	var replaced []PlanWakeupRecord
	for _, text := range []string{"By the lead", "By the owner", "Running", "Withdrawn"} {
		want := PlanWakeup{Every: PlanDuration(2 * time.Hour), Seats: []SeatKey{"desk"}, Text: text}
		set := ScheduleStandingPlanWakeup(7, 100, "Shop", want, now, time.UTC)
		desired = append(desired, want)
		replaced = append(replaced, PlanWakeupRecord{
			Body: text, FirstFireAt: set.FirstFireAt, IntervalSeconds: set.IntervalSeconds, NextFireAt: &overdue,
			Seats: want.Seats, State: WakeupStateActive, PausedAt: &pausedAt,
		})
	}
	replaced[0].PausedBySeat = "lead"
	replaced[2].PausedAt = nil
	replaced[3].State, replaced[3].PausedBySeat = WakeupStateWithdrawn, "lead"

	moved := TransferPlanWakeups(7, 200, "Shop", replaced, desired, now, time.UTC)
	if len(moved) != len(desired) {
		t.Fatalf("moved = %+v", moved)
	}
	for idx, want := range []struct {
		isPaused bool
		bySeat   SeatKey
	}{{true, "lead"}, {true, ""}, {false, ""}, {false, ""}} {
		got := moved[idx]
		if got.IsPaused() != want.isPaused || got.PausedBySeat != want.bySeat || (want.isPaused && !got.PausedAt.Equal(pausedAt)) {
			t.Errorf("%s: paused at %v by %q, want paused %v by %q", got.Body, got.PausedAt, got.PausedBySeat, want.isPaused, want.bySeat)
		}
	}
	if moved[0].NextFireAt == nil || !moved[0].NextFireAt.Equal(overdue) {
		t.Errorf("next time of the paused wake-up = %v, want %v kept for its resume", moved[0].NextFireAt, overdue)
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
