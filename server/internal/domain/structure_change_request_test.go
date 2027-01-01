package domain

import (
	"testing"
	"time"
)

func TestWhoMayChangeAStructureAndItsCrews(t *testing.T) {
	mine, other := int64(7), int64(8)
	validatedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	outside := []PlanParticipant{{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter}}
	plans := map[string]StructurePlan{
		"plain":           {Seats: []Seat{{Key: "desk", Name: "Front desk", Levels: SeatLevels{Highest: CognitiveLevelExpert}}}},
		"max":             {Seats: []Seat{{Key: "desk", Name: "Front desk", Levels: SeatLevels{Highest: CognitiveLevelMax}}}},
		"outside thread":  {Threads: []PlanThread{{Name: "Day to day", Participants: outside}}},
		"outside pattern": {Templates: []PlanThread{{Name: "Case", Participants: outside}}},
		"outside request": {Seats: []Seat{{Name: "Front desk", OpensThreads: &SeatThreadOpening{OnRequestOf: []SeatThreadRequester{SeatThreadForOutside}}}}},
	}
	draft := func(author *int64, plan string) StructureVersion {
		return StructureVersion{AuthorSessionID: author, Plan: plans[plan]}
	}
	closed := func(version StructureVersion) StructureChangeRequest {
		return StructureChangeRequest{Gesture: CrewChangeInstall, Version: version, Mode: CrewObserves, HasClosedDocument: true}
	}
	validated := draft(&other, "max")
	validated.ValidatedAt = &validatedAt
	free := StructureCaller{Sessions: []int64{6, mine}}
	seated := StructureCaller{Sessions: []int64{mine}, CrewID: 3}
	install := func(version StructureVersion, mode CrewMode, taken bool) StructureChangeRequest {
		return StructureChangeRequest{Gesture: CrewChangeInstall, Version: version, Mode: mode, IsRepositoryTaken: taken}
	}
	edit := func(author *int64, effect StructureEffect) StructureChangeRequest {
		return StructureChangeRequest{Gesture: CrewChangeEditDraft, Version: draft(author, "plain"), Effect: effect}
	}
	for name, example := range map[string]struct {
		caller  StructureCaller
		request StructureChangeRequest
		want    StructureVerdict
	}{
		"own draft":                      {free, install(draft(&mine, "plain"), CrewObserves, false), StructureVerdictYes},
		"own draft, closed document":     {free, closed(draft(&mine, "plain")), StructureVerdictAgreement},
		"validated, closed document":     {free, closed(validated), StructureVerdictYes},
		"validated, even up to max":      {free, install(validated, CrewObserves, false), StructureVerdictYes},
		"with a seat":                    {seated, install(validated, CrewObserves, false), StructureVerdictAgreement},
		"repository with a crew":         {free, install(validated, CrewObserves, true), StructureVerdictAgreement},
		"draft of another agent":         {free, install(draft(&other, "plain"), CrewObserves, false), StructureVerdictAgreement},
		"draft of the owner":             {free, install(draft(nil, "plain"), CrewObserves, false), StructureVerdictAgreement},
		"straight to block":              {free, install(validated, CrewBlocks, false), StructureVerdictNo},
		"own draft up to max":            {free, install(draft(&mine, "max"), CrewObserves, false), StructureVerdictNo},
		"own draft, outside in a thread": {free, install(draft(&mine, "outside thread"), CrewObserves, false), StructureVerdictNo},
		"own draft, outside in a model":  {free, install(draft(&mine, "outside pattern"), CrewObserves, false), StructureVerdictNo},
		"own draft, outside may ask":     {free, install(draft(&mine, "outside request"), CrewObserves, false), StructureVerdictNo},
		"tighten an own draft":           {free, edit(&mine, StructureEffectTightens), StructureVerdictYes},
		"widen an own draft":             {free, edit(&mine, StructureEffectWidens), StructureVerdictAgreement},
		"tighten another draft":          {free, edit(nil, StructureEffectTightens), StructureVerdictAgreement},
		"validate":                       {free, StructureChangeRequest{Gesture: CrewChangeValidate}, StructureVerdictAgreement},
		"replace":                        {free, StructureChangeRequest{Gesture: CrewChangeReplace}, StructureVerdictAgreement},
		"remove":                         {free, StructureChangeRequest{Gesture: CrewChangeRemove}, StructureVerdictAgreement},
		"switch the mode":                {free, StructureChangeRequest{Gesture: CrewChangeSwitchMode}, StructureVerdictAgreement},
		"owner, draft up to max":         {StructureCaller{IsOwner: true}, install(draft(&mine, "max"), CrewBlocks, true), StructureVerdictYes},
	} {
		answer := example.caller.AskChange(example.request)
		if answer.Verdict != example.want || (answer.ChangeRefusal() == nil) != (example.want == StructureVerdictYes) {
			t.Errorf("%s: %+v, want %s", name, answer, example.want)
		}
	}
}

func TestACrewIsSeenByThoseItConcerns(t *testing.T) {
	repository, elsewhere, installer := int64(2), int64(3), int64(7)
	crew := CrewAtWork{Crew: Crew{ID: 1, RepositoryID: &repository}, InstalledBy: &installer}
	for name, example := range map[string]struct {
		caller StructureCaller
		want   bool
	}{
		"owner":              {StructureCaller{IsOwner: true}, true},
		"holds a seat":       {StructureCaller{CrewID: 1}, true},
		"same repository":    {StructureCaller{RepositoryID: &repository}, true},
		"installed it":       {StructureCaller{Sessions: []int64{6, 7}}, true},
		"another repository": {StructureCaller{RepositoryID: &elsewhere, Sessions: []int64{5}, CrewID: 4}, false},
		"no repository":      {StructureCaller{}, false},
	} {
		if got := example.caller.Sees(crew); got != example.want {
			t.Errorf("%s: seen %t, want %t", name, got, example.want)
		}
	}
	if (StructureCaller{}).Sees(CrewAtWork{Crew: Crew{ID: 1}}) {
		t.Error("two missing repositories pass for the same one")
	}
}
