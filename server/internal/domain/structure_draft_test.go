package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestAnUnfinishedDraftIsKeptButCannotBePutToWork(t *testing.T) {
	unfinished := map[string]func(*Structure){
		"no purpose":              func(structure *Structure) { structure.Purpose = "" },
		"no seat":                 func(structure *Structure) { structure.Plan = StructurePlan{} },
		"two top seats":           func(structure *Structure) { seatAt(structure, 1).Above = "" },
		"seat without a name":     func(structure *Structure) { seatAt(structure, 0).Name = "" },
		"no number of sessions":   func(structure *Structure) { seatAt(structure, 0).HeldBy = PlanCount{} },
		"no highest level":        func(structure *Structure) { seatAt(structure, 0).Levels.Highest = "" },
		"lowest above highest":    func(structure *Structure) { seatAt(structure, 1).Levels.Lowest = CognitiveLevelMax },
		"no end of sessions":      func(structure *Structure) { seatAt(structure, 0).SessionsEnd = "" },
		"no total of threads":     func(structure *Structure) { seatAt(structure, 1).OpensThreads.Total = nil },
		"no shared thread":        func(structure *Structure) { structure.Plan.Threads = structure.Plan.Threads[:1] },
		"standing without a goal": func(structure *Structure) { structure.Plan.Threads[1].Goal = "" },
		"wake-up without a time":  func(structure *Structure) { structure.Plan.Threads[1].Wakeups[0].At = "" },
		"wake-up without a text":  func(structure *Structure) { structure.Plan.Threads[1].Wakeups[0].Text = "" },
		"template without an end": func(structure *Structure) { structure.Plan.Templates[0].End = PlanThreadEnd{} },
	}
	for name, spoil := range unfinished {
		t.Run(name, func(t *testing.T) {
			structure := supportStructure()
			spoil(&structure)
			if refusal := CheckStructureDraft(structure); refusal != nil {
				t.Errorf("the draft is refused: %s", refusal.Why)
			}
			if refusal := ValidateStructure(structure); refusal == nil || refusal.WhatToDo == "" {
				t.Errorf("got %v, want what is missing", refusal)
			}
		})
	}
}

func TestADraftIsRefusedForWhatIsWrongInItself(t *testing.T) {
	below, zero := -1, 0
	wrong := map[string]func(*Structure){
		"no name":                 func(structure *Structure) { structure.Name = "" },
		"purpose on two lines":    func(structure *Structure) { structure.Purpose = "a\nb" },
		"unknown seat above":      func(structure *Structure) { seatAt(structure, 1).Above = "legal" },
		"seats in a loop":         func(structure *Structure) { seatAt(structure, 0).Above = "billing" },
		"two seats with a key":    func(structure *Structure) { seatAt(structure, 1).Key = "desk" },
		"long name of a seat":     func(structure *Structure) { seatAt(structure, 0).Name = strings.Repeat("a", SeatNameMax+1) },
		"unknown level":           func(structure *Structure) { seatAt(structure, 0).Levels.Highest = "huge" },
		"sessions below zero":     func(structure *Structure) { seatAt(structure, 0).HeldBy.AtMost = below },
		"threshold of zero":       func(structure *Structure) { seatAt(structure, 1).ReinforceAt = &zero },
		"unknown template":        func(structure *Structure) { structure.Plan.Templates = nil },
		"unknown participant":     func(structure *Structure) { structure.Plan.Threads[1].Participants[0].Seat = "legal" },
		"participant twice":       func(structure *Structure) { structure.Plan.Threads[1].Participants[1].Seat = "desk" },
		"wakes an unknown seat":   func(structure *Structure) { structure.Plan.Threads[1].Wakeups[0].Seats = []SeatKey{"legal"} },
		"time that is no time":    func(structure *Structure) { structure.Plan.Threads[1].Wakeups[0].At = "9:00" },
		"answer of nobody known":  func(structure *Structure) { structure.Plan.Templates[0].End.Seats = []SeatKey{"legal"} },
		"wrong behind unfinished": func(structure *Structure) { structure.Purpose = ""; seatAt(structure, 1).Levels.Lowest = "huge" },
	}
	for name, spoil := range wrong {
		t.Run(name, func(t *testing.T) {
			structure := supportStructure()
			spoil(&structure)
			if refusal := CheckStructureDraft(structure); refusal == nil || refusal.Code != apiv3.CodeInvalidField {
				t.Errorf("got %v, want a refusal", refusal)
			}
		})
	}
}

func TestSavingAndValidatingAStructure(t *testing.T) {
	former := StructureSnapshot{Structure: supportStructure()}
	next := StructureSnapshot{Structure: supportStructure()}
	next.Structure.Purpose = "Answer the customers of two shops."
	complete := StructureVersion{Number: 2, Name: "Support", Purpose: "Answer.", Plan: supportStructure().Plan}
	unfinished := complete
	unfinished.Plan = StructurePlan{}
	for _, test := range []struct {
		name string
		got  *Refusal
		want apiv3.RefusalCode
	}{
		{"saved on the last version", CheckStructureSave(former, next, 3, 3), ""},
		{"saved on an older version", CheckStructureSave(former, next, 3, 2), apiv3.CodeStaleVersion},
		{"saved without a change", CheckStructureSave(former, former, 3, 3), apiv3.CodeStructureUnchanged},
		{"validated", CheckStructureValidation(complete, 1, 1), ""},
		{"validated while another one was", CheckStructureValidation(complete, 1, 0), apiv3.CodeStaleVersion},
		{"older than the validated one", CheckStructureValidation(complete, 3, 3), apiv3.CodeStaleVersion},
		{"validated unfinished", CheckStructureValidation(unfinished, 1, 1), apiv3.CodeInvalidField},
	} {
		if test.want == "" && test.got != nil {
			t.Errorf("%s: refused: %s", test.name, test.got.Why)
		}
		if test.want != "" && (test.got == nil || test.got.Code != test.want) {
			t.Errorf("%s: got %v, want %s", test.name, test.got, test.want)
		}
	}
}

func TestWhatIsWrittenInADraftIsSaved(t *testing.T) {
	unlimited := func(structure *Structure) { seatAt(structure, 1).OpensThreads.Total = &PlanCount{Unlimited: true} }
	halfFilled := func(structure *Structure) {
		daily := &structure.Plan.Threads[1]
		daily.Participants = append(daily.Participants, PlanParticipant{Party: PlanPartySeat})
	}
	for name, step := range map[string]struct{ before, after func(*Structure) }{
		"a missing total becomes unlimited": {func(structure *Structure) { seatAt(structure, 1).OpensThreads.Total = nil }, unlimited},
		"an unlimited total is taken out":   {unlimited, func(structure *Structure) { seatAt(structure, 1).OpensThreads.Total = nil }},
		"a seat is given an unlimited total": {
			func(structure *Structure) { seatAt(structure, 1).OpensThreads = nil },
			func(structure *Structure) {
				seatAt(structure, 1).OpensThreads = &SeatThreadOpening{Total: &PlanCount{Unlimited: true}}
			},
		},
		"a second half-filled participant": {halfFilled, func(structure *Structure) { halfFilled(structure); halfFilled(structure) }},
	} {
		before, after := StructureSnapshot{Structure: supportStructure()}, StructureSnapshot{Structure: supportStructure()}
		step.before(&before.Structure)
		step.after(&after.Structure)
		if refusal := CheckStructureSave(before, after, 1, 1); refusal != nil {
			t.Errorf("%s: refused: %s", name, refusal.Why)
		}
	}
	former, same := StructureSnapshot{Structure: supportStructure()}, StructureSnapshot{Structure: supportStructure()}
	same.Structure.Plan.Seats[0].OpensThreads = nil
	former.Structure.Plan.Seats[0].OpensThreads = nil
	same.Documents = map[PlanDocumentKey]int64{}
	same.Structure.Plan.Threads[0].Documents = []PlanDocumentKey{}
	same.Structure.Layout = &StructureLayout{Seats: map[SeatKey]SheetPosition{"desk": {X: 4, Y: 2}}}
	if refusal := CheckStructureSave(former, same, 1, 1); refusal == nil || refusal.Code != apiv3.CodeStructureUnchanged {
		t.Errorf("a draft written the same: %v, want %s", refusal, apiv3.CodeStructureUnchanged)
	}
	other := former
	other.Documents = map[PlanDocumentKey]int64{"price-list": 7}
	if refusal := CheckStructureSave(former, other, 1, 1); refusal != nil {
		t.Errorf("another default document: refused: %s", refusal.Why)
	}
}

func TestDefaultDocumentsAnswerAKeyAndCanBeRead(t *testing.T) {
	plan := supportStructure().Plan
	named := map[PlanDocumentKey]int64{"price-list": 7}
	if refusal := CheckDefaultDocuments(plan, named); refusal != nil {
		t.Errorf("refused: %s", refusal.Why)
	}
	if CheckDefaultDocuments(plan, map[PlanDocumentKey]int64{"charter": 7}) == nil {
		t.Error("a key that the plan does not name is accepted")
	}
	if refusal := CheckReadableDocuments(named, map[int64]string{7: "Prices"}); refusal != nil {
		t.Errorf("refused: %s", refusal.Why)
	}
	if CheckReadableDocuments(named, nil) == nil {
		t.Error("a document that cannot be read is accepted")
	}
}
