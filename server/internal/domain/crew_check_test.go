package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestACrewHasANameAndAMode(t *testing.T) {
	for name, example := range map[string]struct {
		crew string
		mode CrewMode
		want bool
	}{
		"fine":         {"Shop", CrewObserves, true},
		"longest":      {strings.Repeat("é", CrewNameMax), CrewBlocks, true},
		"too long":     {strings.Repeat("é", CrewNameMax+1), CrewBlocks, false},
		"empty":        {" ", CrewObserves, false},
		"two lines":    {"Shop\nBar", CrewObserves, false},
		"unknown mode": {"Shop", "warn", false},
	} {
		if refusal := CheckCrew(example.crew, example.mode); (refusal == nil) != example.want {
			t.Errorf("%s: %v", name, refusal)
		}
	}
}

func TestACrewFollowsTheLastValidatedVersionElseTheLastDraft(t *testing.T) {
	for record, want := range map[*StructureRecord]int{{LastVersion: 3, LastOpen: 3}: 3, {LastVersion: 3, LastOpen: 2}: 2, {LastVersion: 3, LastOpen: 3, LastValidated: 2}: 2} {
		if got := record.FollowedVersion(); got != want {
			t.Errorf("%+v follows %d, want %d", record, got, want)
		}
		refusal := CheckVersionToFollow(StructureVersion{Number: 1}, *record)
		if refusal == nil || refusal.Code != apiv3.CodeStaleVersion {
			t.Errorf("version 1 of %+v: %v", record, refusal)
		}
		if refusal := CheckVersionToFollow(StructureVersion{Number: want}, *record); refusal == nil || refusal.Code != apiv3.CodeInvalidField {
			t.Errorf("an unfinished version %d: %v", want, refusal)
		}
	}
}

func TestAChangeThatChangesNothingIsSaid(t *testing.T) {
	crew := Crew{StructureID: 5, Mode: CrewObserves}
	for name, example := range map[string]struct {
		refusal *Refusal
		want    bool
	}{
		"same mode":         {CheckCrewModeChange(crew, CrewObserves), false},
		"unknown mode":      {CheckCrewModeChange(crew, "warn"), false},
		"other mode":        {CheckCrewModeChange(crew, CrewBlocks), true},
		"same structure":    {CheckReplacement(crew, 5, false), false},
		"another structure": {CheckReplacement(crew, 6, false), true},
	} {
		if (example.refusal == nil) != example.want {
			t.Errorf("%s: %v", name, example.refusal)
		}
	}
}
