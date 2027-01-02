package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestCrewFillClosedLists(t *testing.T) {
	checkPlanList(t, "crew fill statuses", AllCrewFillStatuses())
	if len(AllCrewFillStatuses()) != 2 || CrewFillStatus("unknown").Valid() {
		t.Fatalf("unexpected crew fill statuses: %v", AllCrewFillStatuses())
	}
	checkPlanList(t, "crew fill reasons", AllCrewFillReasons())
	if len(AllCrewFillReasons()) != 6 || CrewFillReason("unknown").Valid() {
		t.Fatalf("unexpected crew fill reasons: %v", AllCrewFillReasons())
	}
}

func TestShouldAutoFillOnInstall(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	draft := StructureVersion{StructureID: 1, Number: 1}
	validated := StructureVersion{StructureID: 1, Number: 2, ValidatedAt: &now}
	owner := StructureCaller{IsOwner: true}
	agent := StructureCaller{IsOwner: false}

	if !ShouldAutoFillOnInstall(owner, draft) {
		t.Error("owner installing draft should auto-fill")
	}
	if !ShouldAutoFillOnInstall(owner, validated) {
		t.Error("owner installing validated should auto-fill")
	}
	if !ShouldAutoFillOnInstall(agent, validated) {
		t.Error("agent installing validated should auto-fill")
	}
	if ShouldAutoFillOnInstall(agent, draft) {
		t.Error("agent installing draft without agreement must install empty")
	}
}

func TestSeatsTopDownStrictTopologicalOrder(t *testing.T) {
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "leaf_b", Name: "Leaf B", Above: "mid_b"},
			{Key: "mid_a", Name: "Mid A", Above: "root_a"},
			{Key: "leaf_a", Name: "Leaf A", Above: "mid_a"},
			{Key: "root_a", Name: "Root A"},
			{Key: "mid_b", Name: "Mid B", Above: "root_a"},
			{Key: "root_b", Name: "Root B"},
		},
	}
	ordered := plan.SeatsTopDown()
	got := make([]SeatKey, 0, len(ordered))
	for _, seat := range ordered {
		got = append(got, seat.Key)
	}
	want := []SeatKey{"root_a", "root_b", "mid_a", "mid_b", "leaf_b", "leaf_a"}
	if !slices.Equal(got, want) {
		t.Fatalf("SeatsTopDown = %v, want %v", got, want)
	}
}

func TestPreferredAutoLevelAndMaxSafety(t *testing.T) {
	cases := []struct {
		name   string
		levels SeatLevels
		want   CognitiveLevel
		canRun bool
	}{
		{"max only refused", SeatLevels{Lowest: CognitiveLevelMax, Highest: CognitiveLevelMax}, "", false},
		{"highest max capped to expert", SeatLevels{Highest: CognitiveLevelMax}, CognitiveLevelStandard, true},
		{"expert to max launches expert", SeatLevels{Lowest: CognitiveLevelExpert, Highest: CognitiveLevelMax}, CognitiveLevelExpert, true},
		{"basic ceiling launches basic", SeatLevels{Highest: CognitiveLevelBasic}, CognitiveLevelBasic, true},
		{"standard to expert launches standard", SeatLevels{Lowest: CognitiveLevelStandard, Highest: CognitiveLevelExpert}, CognitiveLevelStandard, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capped, ok := tc.levels.WithoutMax()
			if ok != tc.canRun {
				t.Fatalf("WithoutMax ok = %t, want %t", ok, tc.canRun)
			}
			if ok && capped.Highest == CognitiveLevelMax {
				t.Fatalf("WithoutMax did not cap max: %+v", capped)
			}
			if got := tc.levels.PreferredAutoLevel(); got != tc.want {
				t.Fatalf("PreferredAutoLevel = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckCrewFillAndCheckFillSeat(t *testing.T) {
	if CheckCrewFill(false, false) != nil {
		t.Fatal("unpaused crew should be fillable")
	}
	refusal := CheckCrewFill(true, false)
	if refusal == nil || refusal.Code != apiv3.CodeStructureRefuses || !errors.Is(refusal, ErrCrewFillPaused) || !strings.Contains(refusal.WhatToDo, "Resume the crew before filling its empty seats.") {
		t.Fatalf("paused refusal = %+v", refusal)
	}
	removing := CheckCrewFill(false, true)
	if removing == nil || removing.Code != apiv3.CodeStructureRefuses || !errors.Is(removing, ErrCrewFillWaitingRemoval) || !strings.Contains(removing.WhatToDo, "Cancel the waiting dissolution") {
		t.Fatalf("waiting removal refusal = %+v", removing)
	}
	both := CheckCrewFill(true, true)
	if both == nil || both.Code != apiv3.CodeStructureRefuses || !errors.Is(both, ErrCrewFillWaitingRemoval) {
		t.Fatalf("paused + waiting removal refusal = %+v, want waiting removal", both)
	}

	underOne := 1
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead", Name: "Lead", HeldBy: PlanCount{AtMost: 1}, SessionsUnder: &underOne, Levels: SeatLevels{Highest: CognitiveLevelExpert}},
			{Key: "dev", Name: "Dev", Above: "lead", HeldBy: PlanCount{AtMost: 1}, Levels: SeatLevels{Highest: CognitiveLevelExpert}, SessionsEnd: SeatSessionEndsWhenDelivered},
			{Key: "review", Name: "Review", Above: "lead", HeldBy: PlanCount{AtMost: 1}, Levels: SeatLevels{Highest: CognitiveLevelExpert}},
			{Key: "ultra", Name: "Ultra", Above: "lead", HeldBy: PlanCount{AtMost: 1}, Levels: SeatLevels{Lowest: CognitiveLevelMax, Highest: CognitiveLevelMax}},
		},
	}
	work := CrewWork{
		CrewID: 9, StructureID: 3, Version: 2, Mode: CrewObserves,
		Situation: CrewSituation{
			Plan: plan,
			Sessions: []CrewSession{
				{Seat: "lead", Lineage: 10},
				{Seat: "dev", Lineage: 20},
			},
		},
	}
	if err := work.CheckFillSeat("lead"); !errors.Is(err, ErrCrewFillNotNeeded) {
		t.Errorf("already held lead: %v", err)
	}
	if err := work.CheckFillSeat("review"); !errors.Is(err, ErrCrewFillNoPlace) {
		t.Errorf("sessions_under full for review: %v", err)
	}
	work.Situation.Sessions = []CrewSession{{Seat: "lead", Lineage: 10}}
	if err := work.CheckFillSeat("dev"); err != nil {
		t.Errorf("empty when_delivered seat dev: %v", err)
	}
	if err := work.CheckFillSeat("ultra"); !errors.Is(err, ErrOutsideLevels) {
		t.Errorf("max-only seat ultra: %v", err)
	}
	work.Situation.PausedManually = true
	if err := work.CheckFillSeat("dev"); !errors.Is(err, ErrCrewFillPaused) {
		t.Errorf("paused crew: %v", err)
	}
	work.Situation.PausedManually = false
	work.Situation.Absences = []CrewAbsence{{Seat: "lead", PauseLifted: false}}
	if err := work.CheckFillSeat("dev"); !errors.Is(err, ErrCrewFillPaused) {
		t.Errorf("auto-paused crew: %v", err)
	}
	work.Situation.Absences = nil
	work.WaitingRemoval = true
	if err := work.CheckFillSeat("dev"); !errors.Is(err, ErrCrewFillWaitingRemoval) {
		t.Errorf("waiting removal crew: %v", err)
	}
}

func TestClassifyAndPickCrewFillReason(t *testing.T) {
	if got := ClassifyCrewFillError(ErrCrewFillNoPlace); got != CrewFillNoPlace {
		t.Errorf("no place = %q", got)
	}
	if got := ClassifyCrewFillError(ErrOutsideLevels); got != CrewFillNoAgent {
		t.Errorf("outside levels = %q", got)
	}
	if got := ClassifyCrewFillError(Conflict(apiv3.CodeAccountExhausted, "no credit", "wait")); got != CrewFillNoAgent {
		t.Errorf("account exhausted = %q", got)
	}
	if got := ClassifyCrewFillError(InvalidInput(apiv3.CodeInvalidField, "no tool", "confirm", apiv3.FieldProblem{Name: "tool"})); got != CrewFillNoAgent {
		t.Errorf("no confirmed tool = %q", got)
	}
	if got := ClassifyCrewFillError(Conflict(apiv3.CodeNoMachine, "no machine", "enroll")); got != CrewFillNoMachine {
		t.Errorf("no machine = %q", got)
	}
	if got := ClassifyCrewFillError(InvalidInput(apiv3.CodeInvalidField, "no repo", "declare", apiv3.FieldProblem{Name: "repo"})); got != CrewFillNoMachine {
		t.Errorf("undeclared repo = %q", got)
	}
	if got := ClassifyCrewFillError(errors.New("boom")); got != CrewFillLaunchFailed {
		t.Errorf("unknown error = %q", got)
	}
	if got := PickCrewFillReason(CrewFillNoMachine, CrewFillNoAgent); got != CrewFillNoAgent {
		t.Errorf("PickCrewFillReason(no_machine, no_agent) = %q", got)
	}
	if got := PickCrewFillReason(CrewFillNoAgent, CrewFillNoMachine); got != CrewFillNoAgent {
		t.Errorf("PickCrewFillReason(no_agent, no_machine) = %q", got)
	}
	if got := PickCrewFillReason(CrewFillNoAgent, CrewFillNoProject); got != CrewFillNoProject {
		t.Errorf("PickCrewFillReason(no_agent, no_project) = %q", got)
	}
}

func TestCountEmptySeatsAndRenderStructureInstalledFill(t *testing.T) {
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead", Name: "Lead"},
			{Key: "dev", Name: "Developer", Above: "lead"},
			{Key: "qa", Name: "QA", Above: "lead"},
		},
	}
	crew := CrewAtWork{
		Crew: Crew{ID: 4, Name: "Alpha", Mode: CrewObserves},
		Held: map[SeatKey]int{"lead": 1},
	}
	if empty := crew.CountEmptySeats(plan); empty != 2 {
		t.Fatalf("CountEmptySeats = %d, want 2", empty)
	}
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	sheet := StructureSheet{
		Record:    StructureRecord{ID: 1, Name: "Team", LastVersion: 1, LastValidated: 1},
		Version:   StructureVersion{StructureID: 1, Number: 1, Name: "Team", ValidatedAt: &now, Plan: plan},
		Installed: &crew.Crew,
		Fill: &CrewFillResult{
			CrewID: 4,
			Seats: []CrewFillSeat{
				{Seat: "lead", Name: "Lead", Status: CrewFillLaunched, ActionID: 10},
				{Seat: "dev", Name: "Developer", Status: CrewFillFailed, Reason: CrewFillLevelMax},
				{Seat: "qa", Name: "QA", Status: CrewFillFailed, Reason: CrewFillNoProject},
			},
		},
	}
	rendered := RenderStructureInstalled(sheet)
	if !strings.Contains(rendered, `Seats started: lead ("Lead").`) ||
		!strings.Contains(rendered, `dev ("Developer"): seat only accepts max level`) ||
		!strings.Contains(rendered, `qa ("QA"): no project chosen for this crew`) {
		t.Fatalf("rendered installed sheet missing fill details:\n%s", rendered)
	}
	draftSheet := StructureSheet{
		Record:    StructureRecord{ID: 1, Name: "Team", LastVersion: 1},
		Version:   StructureVersion{StructureID: 1, Number: 1, Name: "Team", Plan: plan},
		Installed: &crew.Crew,
	}
	draftText := RenderStructureInstalled(draftSheet)
	if !strings.Contains(draftText, "No agent was started: this draft crew stays empty until the owner fills it.") {
		t.Fatalf("draft installed sheet missing empty draft notice:\n%s", draftText)
	}
}
