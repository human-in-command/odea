package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestARequestStandsWhileNothingMoved(t *testing.T) {
	removedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	touched := []StructureChangeCrew{{CrewID: 4, FormerStructureID: 1, FormerVersion: 2}}
	crews := func(crew Crew) map[int64]Crew { return map[int64]Crew{4: crew} }
	same := crews(Crew{ID: 4, StructureID: 1, Version: 2})
	draft := StructureRecord{LastVersion: 3, LastOpen: 2}
	for name, example := range map[string]struct {
		change StructureChangeRecord
		target StructureRecord
		crews  map[int64]Crew
		want   bool
	}{
		"draft":                               {StructureChangeRecord{Gesture: CrewChangeEditDraft, Version: 3, BaseVersion: 2}, draft, nil, true},
		"draft, a newer version":              {StructureChangeRecord{Gesture: CrewChangeEditDraft, Version: 3, BaseVersion: 2}, StructureRecord{LastVersion: 4, LastOpen: 2}, nil, false},
		"draft, crews moved":                  {StructureChangeRecord{Gesture: CrewChangeEditDraft, Version: 3, BaseVersion: 1}, draft, nil, false},
		"draft, validated meanwhile":          {StructureChangeRecord{Gesture: CrewChangeEditDraft, Version: 3, BaseVersion: 2}, StructureRecord{LastVersion: 3, LastValidated: 2}, nil, false},
		"validation":                          {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 2, BaseVersion: 2}, draft, nil, true},
		"validation, already done":            {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 2, BaseVersion: 2}, StructureRecord{LastVersion: 3, LastValidated: 2}, nil, false},
		"first validation":                    {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 1, BaseVersion: 0}, StructureRecord{LastVersion: 1, LastOpen: 1}, nil, true},
		"first validation, already done":      {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 1, BaseVersion: 0}, StructureRecord{LastVersion: 1, LastValidated: 1}, nil, false},
		"first validation, another validated": {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 2, BaseVersion: 0}, StructureRecord{LastVersion: 2, LastValidated: 1}, nil, false},
		"subsequent validation":               {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 2, BaseVersion: 1}, StructureRecord{LastVersion: 2, LastValidated: 1}, nil, true},
		"subsequent validation, moved on":     {StructureChangeRecord{Gesture: CrewChangeValidate, Version: 3, BaseVersion: 1}, StructureRecord{LastVersion: 3, LastValidated: 2}, nil, false},
		"install":                             {StructureChangeRecord{Gesture: CrewChangeInstall, Version: 2}, draft, nil, true},
		"install of an older version":         {StructureChangeRecord{Gesture: CrewChangeInstall, Version: 1}, draft, nil, false},
		"replace":                             {StructureChangeRecord{Gesture: CrewChangeReplace, Version: 2, Crews: touched}, draft, same, true},
		"replace, crew moved":                 {StructureChangeRecord{Gesture: CrewChangeReplace, Version: 2, Crews: touched}, draft, crews(Crew{ID: 4, StructureID: 1, Version: 1}), false},
		"remove":                              {StructureChangeRecord{Gesture: CrewChangeRemove, Version: 2, Crews: touched}, draft, same, true},
		"remove, crew replaced":               {StructureChangeRecord{Gesture: CrewChangeRemove, Version: 2, Crews: touched}, draft, crews(Crew{ID: 4, StructureID: 9, Version: 2}), false},
		"remove, crew removed":                {StructureChangeRecord{Gesture: CrewChangeRemove, Version: 2, Crews: touched}, draft, crews(Crew{ID: 4, StructureID: 1, Version: 2, RemovedAt: &removedAt}), false},
		"remove, crew unknown":                {StructureChangeRecord{Gesture: CrewChangeRemove, Version: 2, Crews: touched}, draft, nil, false},
		"archive":                             {StructureChangeRecord{Gesture: CrewChangeArchive, Version: 3}, draft, nil, true},
		"archive, a newer version":            {StructureChangeRecord{Gesture: CrewChangeArchive, Version: 2}, draft, nil, false},
		"archive, already archived":           {StructureChangeRecord{Gesture: CrewChangeArchive, Version: 3}, StructureRecord{LastVersion: 3, ArchivedAt: &removedAt}, nil, false},
	} {
		if got := example.change.StillStands(example.target, example.crews); got != example.want {
			t.Errorf("%s: stands %t, want %t", name, got, example.want)
		}
	}
}

func TestWhichRequestsACallerReplaces(t *testing.T) {
	mine, other := int64(7), int64(8)
	shop, bakery := int64(2), int64(3)
	onCrew := func(crewID int64) []StructureChangeCrew { return []StructureChangeCrew{{CrewID: crewID}} }
	pending := []StructureChangeRecord{
		{ID: 1, StructureID: 5, Gesture: CrewChangeValidate, AuthorSessionID: &other, Author: &StructureAuthor{Agent: "claude@workstation", SessionCode: "aaaaa"}},
		{ID: 2, StructureID: 6, Gesture: CrewChangeEditDraft, AuthorSessionID: &mine},
		{ID: 3, StructureID: 5, Gesture: CrewChangeInstall, AuthorSessionID: &mine, Setup: &StructureChangeSetup{RepositoryID: &shop}},
		{ID: 4, StructureID: 5, Gesture: CrewChangeInstall, AuthorSessionID: &other, Setup: &StructureChangeSetup{}},
		{ID: 5, StructureID: 5, Gesture: CrewChangeReplace, AuthorSessionID: &other, AuthorIsGone: true, Crews: onCrew(1)},
		{ID: 6, StructureID: 6, Gesture: CrewChangeRemove, AuthorSessionID: &other, Crews: onCrew(2)},
	}
	caller := StructureCaller{Sessions: []int64{mine}}
	install := func(repositoryID *int64) StructureChangeRecord {
		return StructureChangeRecord{StructureID: 5, Gesture: CrewChangeInstall, Setup: &StructureChangeSetup{RepositoryID: repositoryID}}
	}
	for name, example := range map[string]struct {
		asked     StructureChangeRecord
		want      []int64
		waitsFor  int64
		mentioned string
	}{
		"draft beside another agent":    {StructureChangeRecord{StructureID: 5, Gesture: CrewChangeEditDraft}, nil, 1, "claude@workstation#aaaaa"},
		"its own draft":                 {StructureChangeRecord{StructureID: 6, Gesture: CrewChangeValidate}, []int64{2}, 0, ""},
		"another structure":             {StructureChangeRecord{StructureID: 7, Gesture: CrewChangeValidate}, nil, 0, ""},
		"same repository":               {install(&shop), []int64{3}, 0, ""},
		"another repository":            {install(&bakery), nil, 0, ""},
		"without a repository":          {install(nil), nil, 4, "another agent"},
		"crew asked by one who is gone": {StructureChangeRecord{StructureID: 9, Gesture: CrewChangeRemove, Crews: onCrew(1)}, []int64{5}, 0, ""},
		"mode asked beside another":     {StructureChangeRecord{StructureID: 9, Gesture: CrewChangeSwitchMode, Crews: onCrew(2)}, nil, 6, "another agent"},
		"crew asked by another":         {StructureChangeRecord{StructureID: 9, Gesture: CrewChangeReplace, Crews: onCrew(2)}, nil, 6, "another agent"},
	} {
		replaced, refusal := caller.ReplacesRequests(example.asked, pending)
		if !slices.Equal(replaced, example.want) || (refusal != nil) != (example.waitsFor != 0) {
			t.Errorf("%s: replaces %v, refusal %+v", name, replaced, refusal)
			continue
		}
		if refusal != nil && (refusal.Code != apiv3.CodeStructureRequestPending || refusal.Details["request_id"] != example.waitsFor || !strings.Contains(refusal.Why, example.mentioned)) {
			t.Errorf("%s: %+v", name, refusal)
		}
	}
}

func TestWhatTheAuthorOfARequestIsTold(t *testing.T) {
	for state, want := range map[StructureChangeState]string{
		StructureChangeApplied:  `The owner accepted your request #3 about the structure "Support": its crews now follow version 2, which stays a draft. The owner says: Fine`,
		StructureChangeRefused:  `The owner refused your request #3 about the structure "Support": nothing was applied. The owner says: Fine`,
		StructureChangeClosed:   `The owner closed your request #3 about the structure "Support" without an answer: nothing was applied. You may ask again. The owner says: Fine`,
		StructureChangeOutdated: `The structure changed since your request #3 about the structure "Support": nothing was applied, and the request is closed. Read the structure again before you ask again.`,
	} {
		change := StructureChangeRecord{ID: 3, Version: 2, Gesture: CrewChangeEditDraft, State: state, Answer: &StructureChangeAnswer{Reason: " Fine "}}
		if got := change.LineToAuthor("Support", false); got != want {
			t.Errorf("%s: %s", state, got)
		}
	}
	for _, gesture := range AllCrewChangeGestures() {
		if (StructureChangeRecord{Gesture: gesture}).whatWasApplied() == "" {
			t.Errorf("%s: nothing is said of what applies", gesture)
		}
	}
}

func TestARequestThatChangesNothingIsRefused(t *testing.T) {
	changed := StructureComparison{Changes: []StructureChange{{}}}
	for name, example := range map[string]struct {
		gesture       CrewChangeGesture
		lastValidated int
		comparison    StructureComparison
		isRefused     bool
	}{
		"draft without a change":       {CrewChangeEditDraft, 0, StructureComparison{}, true},
		"draft with a change":          {CrewChangeEditDraft, 0, changed, false},
		"first validation":             {CrewChangeValidate, 0, StructureComparison{}, false},
		"validation without a change":  {CrewChangeValidate, 1, StructureComparison{}, true},
		"validation with a change":     {CrewChangeValidate, 1, changed, false},
		"removal, never about changes": {CrewChangeRemove, 1, StructureComparison{}, false},
	} {
		refusal := CheckStructureRequestChanges(StructureChangeRecord{Gesture: example.gesture}, example.lastValidated, example.comparison)
		if (refusal != nil) != example.isRefused {
			t.Errorf("%s: %+v", name, refusal)
		}
	}
}

func TestTheTotalWhenEverySeatIsFull(t *testing.T) {
	limit := func(under int) *int { return &under }
	one, three, unlimited := PlanCount{AtMost: 1}, PlanCount{AtMost: 3}, PlanCount{Unlimited: true}
	team := func(under *int, last PlanCount) []Seat {
		return []Seat{
			{Key: "lead", HeldBy: one, SessionsUnder: under}, {Key: "first", Above: "lead", HeldBy: three},
			{Key: "second", Above: "lead", HeldBy: three}, {Key: "third", Above: "lead", HeldBy: last},
		}
	}
	for name, example := range map[string]struct {
		seats []Seat
		want  PlanCount
	}{
		"no limit under the top":       {team(nil, three), PlanCount{AtMost: 10}},
		"four under the top":           {team(limit(4), three), PlanCount{AtMost: 5}},
		"four, one seat is unlimited":  {team(limit(4), unlimited), PlanCount{AtMost: 5}},
		"nine under the top":           {team(limit(9), three), PlanCount{AtMost: 10}},
		"a limit that is never met":    {team(limit(40), three), PlanCount{AtMost: 10}},
		"none under the top":           {team(limit(0), three), one},
		"unlimited, and nothing above": {team(nil, unlimited), unlimited},
		"the top itself is unlimited":  {[]Seat{{Key: "lead", HeldBy: unlimited, SessionsUnder: limit(4)}}, unlimited},
		"a limit two levels down": {[]Seat{
			{Key: "lead", HeldBy: one}, {Key: "chief", Above: "lead", HeldBy: one, SessionsUnder: limit(2)}, {Key: "hands", Above: "chief", HeldBy: unlimited},
		}, PlanCount{AtMost: 4}},
		"a limit on every level below": {[]Seat{
			{Key: "lead", HeldBy: one, SessionsUnder: limit(3)}, {Key: "chief", Above: "lead", HeldBy: one}, {Key: "hands", Above: "chief", HeldBy: PlanCount{AtMost: 5}},
		}, PlanCount{AtMost: 4}},
	} {
		if got := (StructurePlan{Seats: example.seats}).SessionsWhenFull(); got != example.want {
			t.Errorf("%s: %+v, want %+v", name, got, example.want)
		}
	}
}

func TestARequestAboutTheModeStandsUntilTheCrewMoves(t *testing.T) {
	removedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	request := StructureChangeRecord{Gesture: CrewChangeSwitchMode, Version: 2, Crews: []StructureChangeCrew{
		{CrewID: 4, CrewName: "Shop", FormerStructureID: 1, FormerVersion: 2, FormerMode: CrewObserves, Mode: CrewBlocks},
	}}
	for name, example := range map[string]struct {
		crew Crew
		want bool
	}{
		"nothing moved":       {Crew{ID: 4, StructureID: 1, Version: 2, Mode: CrewObserves}, true},
		"a newer version":     {Crew{ID: 4, StructureID: 1, Version: 3, Mode: CrewObserves}, false},
		"already switched":    {Crew{ID: 4, StructureID: 1, Version: 2, Mode: CrewBlocks}, false},
		"another structure":   {Crew{ID: 4, StructureID: 2, Version: 2, Mode: CrewObserves}, false},
		"removed":             {Crew{ID: 4, StructureID: 1, Version: 2, Mode: CrewObserves, RemovedAt: &removedAt}, false},
		"a crew nobody knows": {Crew{ID: 5}, false},
	} {
		if got := request.StillStands(StructureRecord{}, map[int64]Crew{example.crew.ID: example.crew}); got != example.want {
			t.Errorf("%s: stands %v", name, got)
		}
	}
	if got := request.whatWasApplied(); got != `the crew "Shop" is now in block mode` {
		t.Errorf("applied = %q", got)
	}
}

func TestACrewThatIsNotSeenIsCountedWithoutItsName(t *testing.T) {
	change := StructureChangeRecord{Crews: []StructureChangeCrew{{CrewID: 1, CrewName: "Shop"}, {CrewID: 2, CrewName: "Bakery"}}}
	shown := change.SeenWith([]CrewAtWork{{Crew: Crew{ID: 2}}})
	if len(shown.Crews) != 1 || shown.Crews[0].CrewName != "Bakery" || shown.HiddenCrews != 1 || change.Crews[0].CrewName != "Shop" {
		t.Errorf("shown = %+v, kept %+v", shown, change)
	}
}

func TestWhatTheAuthorIsToldOfAnArchivedStructure(t *testing.T) {
	for gesture, want := range map[CrewChangeGesture]string{
		CrewChangeValidate: `The structure "Support" is archived: your request #4 is closed, and nothing was applied. Ask the owner to restore it, or duplicate it and work on the copy.`,
		CrewChangeArchive:  `The structure "Support" is archived: your request #4 is closed.`,
	} {
		change := StructureChangeRecord{ID: 4, Gesture: gesture, State: StructureChangeOutdated}
		if got := change.LineToAuthor("Support", true); got != want {
			t.Errorf("%s: %q", gesture, got)
		}
	}
}
