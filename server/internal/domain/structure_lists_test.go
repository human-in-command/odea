package domain

import "testing"

type planListValue interface {
	comparable
	Valid() bool
}

func checkPlanList[T planListValue](t *testing.T, name string, values []T) {
	t.Helper()
	seen := map[T]bool{}
	for _, value := range values {
		if !value.Valid() || seen[value] {
			t.Errorf("%s: %v is listed twice or not valid", name, value)
		}
		seen[value] = true
	}
	var unset T
	if unset.Valid() {
		t.Errorf("%s: the empty value is valid", name)
	}
}

func TestStructureClosedLists(t *testing.T) {
	checkPlanList(t, "seat constraints", AllSeatConstraints())
	checkPlanList(t, "thread constraints", AllPlanThreadConstraints())
	checkPlanList(t, "thread requesters", AllSeatThreadRequesters())
	checkPlanList(t, "session ends", AllSeatSessionEnds())
	checkPlanList(t, "parties", AllPlanParties())
	checkPlanList(t, "entries", AllPlanParticipantEntries())
	checkPlanList(t, "thread ends", AllPlanThreadEndKinds())
	checkPlanList(t, "weekdays", AllPlanWeekdays())
	checkPlanList(t, "version states", AllStructureVersionStates())
	checkPlanList(t, "sheet blocks", AllSheetBlockKinds())
	checkPlanList(t, "crew modes", AllCrewModes())
	checkPlanList(t, "hold ends", AllSeatHoldEnds())
	checkPlanList(t, "gestures", AllStructureGestureKinds())
	checkPlanList(t, "verdicts", AllStructureVerdicts())
	checkPlanList(t, "reasons", AllStructureAnswerReasons())
	checkPlanList(t, "effects", AllStructureEffects())
	checkPlanList(t, "objects", AllStructureObjects())
	checkPlanList(t, "changes", AllStructureChangeKinds())
	checkPlanList(t, "crew changes", AllCrewChangeGestures())
	checkPlanList(t, "change states", AllStructureChangeStates())
	checkPlanList(t, "plan problems", AllPlanProblemCodes())
	checkPlanList(t, "ready sessions", AllStructureReadySessions())
	checkPlanList(t, "replay gaps", AllStructureReplayGapCauses())
	if len(AllSeatConstraints()) != 10 || len(AllPlanThreadConstraints()) != 6 {
		t.Errorf("a seat has 10 constraints and a thread 6, got %d and %d",
			len(AllSeatConstraints()), len(AllPlanThreadConstraints()))
	}
}
