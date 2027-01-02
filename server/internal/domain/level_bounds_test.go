package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestAReplacementStaysWithinTheLevelsOfItsSeat(t *testing.T) {
	between := SeatLevels{Lowest: CognitiveLevelStandard, Highest: CognitiveLevelAdvanced}
	for _, tc := range []struct {
		levels      SeatLevels
		asked, want CognitiveLevel
	}{
		{between, CognitiveLevelExpert, CognitiveLevelAdvanced},
		{between, CognitiveLevelBasic, CognitiveLevelStandard},
		{between, CognitiveLevelStandard, CognitiveLevelStandard},
		{between, "", ""},
		{SeatLevels{}, CognitiveLevelMax, CognitiveLevelMax},
		{SeatLevels{Lowest: CognitiveLevelMax}, CognitiveLevelBasic, CognitiveLevelBasic},
		{SeatLevels{Highest: CognitiveLevelBasic}, CognitiveLevelMax, CognitiveLevelBasic},
	} {
		if got := tc.levels.Within(tc.asked); got != tc.want {
			t.Errorf("%+v gives %q for %q, want %q", tc.levels, got, tc.asked, tc.want)
		}
	}
}

func TestOnlyABlockingCrewBoundsTheLevelOfAReplacement(t *testing.T) {
	work := observedCrewWork()
	asked := AskedGesture{Kind: StructureGestureChangeLevel, Targets: []RecordedActor{lowActor.Asked}}
	around := GestureSurroundings{Asked: []GestureActor{lowActor}}
	if got := work.LevelBounds(asked, around); got.IsBounded() {
		t.Fatalf("observing crew bounds %+v", got)
	}
	work.Mode = CrewBlocks
	seat, _ := work.Situation.Plan.seat("low")
	if got := work.LevelBounds(asked, around); got != seat.Levels {
		t.Fatalf("bounds = %+v, want %+v", got, seat.Levels)
	}
}

func TestADocumentQuestionWithoutASeatSaysHowToAskInWriting(t *testing.T) {
	stopped := &StoppedGesture{Needed: &NeededAgreement{Gesture: StructureGestureQuestionOwner, Why: "Not foreseen."}}
	if refusal := stopped.WithoutAgreement(); !strings.Contains(refusal.WhatToDo, "without choices") {
		t.Errorf("refusal = %+v", refusal)
	}
}

func TestTheSameLaunchIsStoppedOnlyByABlockingCrew(t *testing.T) {
	asked := AskedGesture{Kind: StructureGestureLaunchSession, By: leftActor.Asked, Seat: "low", Run: AskedRun{Level: CognitiveLevelMax}}
	around := GestureSurroundings{Asked: []GestureActor{leftActor}}
	work := observedCrewWork()
	if stopped := work.Settle(asked, around); stopped != nil {
		t.Fatalf("observing crew stops %+v", stopped.Refusal)
	}
	work.Mode = CrewBlocks
	if work.Settle(asked, around) == nil {
		t.Fatal("a level above the seat is launched")
	}
	asked.IsHandover = true
	if stopped := work.Settle(asked, around); stopped != nil {
		t.Fatalf("a handoff is refused: %+v", stopped.Refusal)
	}
}

func TestARetriedLaunchKeepsTheLevelsOfItsSeat(t *testing.T) {
	work := observedCrewWork()
	work.Mode, work.RepeatedSeat = CrewBlocks, "low"
	seat, _ := work.Situation.Plan.seat("low")
	if got := work.LevelBounds(AskedGesture{Repeats: 4}, GestureSurroundings{}); got != seat.Levels || !got.IsBounded() {
		t.Errorf("bounds = %+v, want %+v", got, seat.Levels)
	}
}

func TestALaunchWithoutASeatIsRetriedAtMostAtItsLaunchersLevel(t *testing.T) {
	work := observedCrewWork()
	work.Mode = CrewBlocks
	launcher := leftActor.memberOf(work.CrewID)
	want := SeatLevels{Highest: firstKnownLevel(work.Situation.session(launcher.Lineage).Level)}
	around := GestureSurroundings{Asked: []GestureActor{leftActor}}
	if got := work.LevelBounds(AskedGesture{Repeats: 4, By: leftActor.Asked}, around); got != want || !got.IsBounded() {
		t.Errorf("bounds = %+v, want %+v", got, want)
	}
}

func TestACrewHoldingAPlaceForARetriedLaunchIsTouched(t *testing.T) {
	around := GestureSurroundings{Reserved: 7}
	if got := around.CrewsTouchedBy(AskedGesture{Kind: StructureGestureLaunchSession, Repeats: 4}); !slices.Equal(got, []int64{7}) {
		t.Errorf("crews = %v, want 7", got)
	}
}

func TestOnlyAMaxLevelAskedReachesMax(t *testing.T) {
	for _, levels := range []SeatLevels{{Lowest: CognitiveLevelExpert, Highest: CognitiveLevelMax}, {Highest: CognitiveLevelMax}} {
		if ranks := levels.RanksNear(ExpertRank); slices.Contains(ranks, MaxRank) || !slices.Contains(ranks, ExpertRank) {
			t.Errorf("%+v tries ranks %v for expert", levels, ranks)
		}
		if ranks := levels.RanksNear(MaxRank); !slices.Contains(ranks, MaxRank) {
			t.Errorf("%+v tries ranks %v for max", levels, ranks)
		}
	}
}
