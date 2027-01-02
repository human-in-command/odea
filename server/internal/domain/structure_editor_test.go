package domain

import (
	"strings"
	"testing"
)

func TestStructuresAreWrittenByTheOwnerAndTheirAgents(t *testing.T) {
	owner, refusal := StructureEditorOf(Actor{Kind: ActorOperator, UserID: 4})
	if refusal != nil || owner.OwnerUserID != 4 || owner.SessionID != nil {
		t.Errorf("owner = %+v, %v", owner, refusal)
	}
	agent, refusal := StructureEditorOf(Actor{Kind: ActorSession, UserID: 4, SessionID: 9})
	if refusal != nil || agent.OwnerUserID != 4 || agent.SessionID == nil || *agent.SessionID != 9 {
		t.Errorf("agent = %+v, %v", agent, refusal)
	}
	for _, actor := range []Actor{{}, {Kind: ActorOperator}, {Kind: ActorSession, UserID: 4}, {Kind: ActorMachine, UserID: 4}, {Kind: ActorGateway, UserID: 4}} {
		if _, refusal := StructureEditorOf(actor); refusal == nil {
			t.Errorf("%+v is let in", actor)
		}
	}
}

func TestPositionsNameKeysAndStayBounded(t *testing.T) {
	many := map[SeatKey]SheetPosition{}
	for count := range StructureSeatsMax + 1 {
		many[SeatKey(strings.Repeat("a", count%39+1)+string(rune('a'+count%26)))] = SheetPosition{}
	}
	for name, layout := range map[string]StructureLayout{
		"long key":      {Seats: map[SeatKey]SheetPosition{SeatKey(strings.Repeat("a", 41)): {}}},
		"empty key":     {Threads: map[PlanThreadKey]SheetPosition{"": {}}},
		"malformed key": {Threads: map[PlanThreadKey]SheetPosition{"Day to day": {}}},
		"too many":      {Seats: many},
	} {
		if layout.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestACopiedLayoutKeepsTheBlocksOfThePlan(t *testing.T) {
	plan := StructurePlan{Seats: []Seat{{Key: "desk"}, {Key: "billing"}}, Templates: []PlanThread{{Key: "case"}}}
	kept := StructureLayout{
		Seats:   map[SeatKey]SheetPosition{"desk": {X: 1}, "gone": {X: 2}},
		Threads: map[PlanThreadKey]SheetPosition{"case": {Y: 3}, "gone": {Y: 4}},
	}.Within(plan)
	if len(kept.Seats) != 1 || kept.Seats["desk"].X != 1 || len(kept.Threads) != 1 || kept.Threads["case"].Y != 3 {
		t.Errorf("kept %+v", kept)
	}
}

func TestTheMissingListsOfAPlanAreWrittenEmpty(t *testing.T) {
	plan, refusal := ReadStructurePlan([]byte(`{"threads":[{"key":"daily","wakeups":[{}]}],"templates":[{"key":"case"}]}`))
	if refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
	if plan.Seats == nil || plan.Threads[0].Participants == nil || plan.Threads[0].Wakeups[0].Seats == nil || plan.Templates[0].Participants == nil {
		t.Errorf("plan = %#v", plan)
	}
}

func TestTheReasonOfAChangeIsBounded(t *testing.T) {
	if refusal := CheckStructureReason(strings.Repeat("é", StructureReasonMax)); refusal != nil {
		t.Errorf("refused: %s", refusal.Why)
	}
	if CheckStructureReason(strings.Repeat("é", StructureReasonMax+1)) == nil {
		t.Error("a reason past the bound is accepted")
	}
	if refusal := CheckStructureAnswerReason(strings.Repeat("é", StructureAnswerReasonMax)); refusal != nil {
		t.Errorf("answer reason refused at limit: %s", refusal.Why)
	}
	if refusal := CheckStructureAnswerReason(strings.Repeat("é", StructureAnswerReasonMax+1)); refusal == nil {
		t.Error("an answer reason past 4000 runes is accepted")
	}
}

func TestAStructureIsValidatedOnceItsLastVersionIs(t *testing.T) {
	for record, want := range map[*StructureRecord]StructureVersionState{
		{LastVersion: 1}:                   StructureVersionDraft,
		{LastVersion: 2, LastValidated: 1}: StructureVersionDraft,
		{LastVersion: 2, LastValidated: 2}: StructureVersionValidated,
	} {
		if got := record.State(); got != want {
			t.Errorf("%+v is %s, want %s", record, got, want)
		}
	}
}
