package domain

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func crewMovePlan(seats ...Seat) StructureSnapshot {
	return StructureSnapshot{Structure: Structure{Name: "Support", Plan: StructurePlan{Seats: seats}}}
}

func TestWhatACrewMoveTellsTheSeats(t *testing.T) {
	move := CrewMove{
		Crew: CrewAtWork{Crew: Crew{Name: "Shop"}},
		Before: crewMovePlan(Seat{Key: "desk", Name: "Front desk", Brief: "Greet."}, Seat{Key: "billing", Name: "Billing", Brief: "Count."},
			Seat{Key: "stock", Name: "Stock", Brief: "Store."}, Seat{Key: "lead", Name: "Lead", Brief: "Lead."}),
		After: crewMovePlan(Seat{Key: "desk", Name: "Front desk", Brief: "Greet for {name}.\n"}, Seat{Key: "stock", Name: "Stock"},
			Seat{Key: "lead", Name: "Lead", Brief: "Lead. "}, Seat{Key: "night", Name: "Night", Brief: "Watch."}),
	}
	want := map[SeatKey]string{
		"desk":    "The brief of your seat \"Front desk\" changed. This one replaces it:\nGreet for Shop.",
		"billing": `You no longer hold the seat "Billing" of the crew "Shop". Its brief and its limits no longer apply to you. Go on with your task.`,
		"stock":   `The brief of your seat "Stock" was removed: it no longer applies.`,
	}
	if got := move.LinesToSeats(nil, WelcomeAskHuman{}); !maps.Equal(got, want) {
		t.Errorf("lines = %q", got)
	}
	if kept := move.KeptSeats(); !slices.Equal(kept, []SeatKey{"desk", "stock", "lead", "night"}) {
		t.Errorf("kept = %v", kept)
	}
}

func TestTakingSomethingAwayFromAHeldSeatIsConfirmed(t *testing.T) {
	both := crewMovePlan(Seat{Key: "desk", Name: "Front desk"}, Seat{Key: "billing", Name: "Billing"})
	held := CrewAtWork{Crew: Crew{ID: 4, Name: "Shop"}, Held: map[SeatKey]int{"billing": 1}}
	removed := CrewMove{Crew: held, Before: both, After: crewMovePlan(Seat{Key: "desk", Name: "Front desk"})}
	refusal := (StructureCaller{IsOwner: true}).CheckCrewMoves([]CrewMove{removed}, false)
	if refusal == nil || refusal.Code != apiv3.CodeConfirmationRequired || !strings.Contains(refusal.Why, `crew "Shop": "Billing"`) {
		t.Errorf("refusal = %+v", refusal)
	}
	want := []CrewHeldSeats{{CrewID: 4, CrewName: "Shop", Seats: []CrewHeldSeat{{Key: "billing", Name: "Billing", Sessions: 1}}}}
	if refusal != nil && !reflect.DeepEqual(refusal.Details[heldSeatsDetail], want) {
		t.Errorf("held seats = %+v", refusal.Details[heldSeatsDetail])
	}
	if refusal := (StructureCaller{IsOwner: true}).CheckCrewMoves([]CrewMove{{Crew: held, Before: both}}, false); refusal == nil {
		t.Error("a held crew is removed without a confirmation")
	}
	empty := removed
	empty.Crew.Held = map[SeatKey]int{"desk": 2}
	for name, moves := range map[string][]CrewMove{"nobody there": {empty}, "nothing removed": {{Crew: held, Before: both, After: both}}, "no crew": nil} {
		if refusal := (StructureCaller{IsOwner: true}).CheckCrewMoves(moves, false); refusal != nil {
			t.Errorf("%s: %s", name, refusal.Why)
		}
	}
	if refusal := (StructureCaller{IsOwner: true}).CheckCrewMoves([]CrewMove{removed}, true); refusal != nil {
		t.Errorf("confirmed: %s", refusal.Why)
	}
}

func TestAKeptSeatHearsOfItsLimitsAndOfTheSeatAbove(t *testing.T) {
	human := WelcomeAskHuman{Name: ptrStr("Alice")}
	holders := map[SeatKey][]string{"lead": {"claude@workstation#aaaaa"}, "top": {"claude@workstation#bbbbb"}}
	before := StructureSnapshot{Structure: Structure{Name: "Support", Plan: welcomeSeatPlan()}}
	const limits = `The limits of your seat "Front desk" changed. They are now: level from standard to expert · held by 2 sessions at most · under it, 3 sessions at most · `
	const end = ` · may not question Alice · answers a request within 30m · its sessions end once their work is delivered.`
	for name, example := range map[string]struct {
		change        func(*Seat)
		isReplacement bool
		want          string
	}{
		"nothing":             {func(*Seat) {}, false, ""},
		"another structure":   {func(*Seat) {}, true, ""},
		"a reinforcement":     {func(seat *Seat) { one := 1; seat.ReinforceAt = &one }, false, ""},
		"fewer threads":       {func(seat *Seat) { seat.OpensThreads = &SeatThreadOpening{Total: &PlanCount{AtMost: 1}} }, false, limits + "opens 1 thread at most" + end},
		"limits and the plan": {func(seat *Seat) { seat.OpensThreads = nil }, true, "Your crew \"Shop\" now follows the structure \"Night\".\n" + limits + "no thread to open is planned" + end},
		"under the top":       {func(seat *Seat) { seat.Above = "top" }, false, `What is above your seat changed. Above you: "Direction", held by claude@workstation#bbbbb.`},
		"limits and brief": {func(seat *Seat) { seat.OpensThreads, seat.Brief = nil, "Answer {name}." }, false,
			limits + "no thread to open is planned" + end + "\nThe brief of your seat \"Front desk\" changed. This one replaces it:\nAnswer Shop."},
	} {
		after := StructureSnapshot{Structure: Structure{Name: "Night", Plan: welcomeSeatPlan()}}
		example.change(&after.Structure.Plan.Seats[2])
		move := CrewMove{Crew: CrewAtWork{Crew: Crew{Name: "Shop"}}, Before: before, After: after, IsReplacement: example.isReplacement}
		if got := move.LinesToSeats(holders, human); got["desk"] != example.want || len(got) > 1 {
			t.Errorf("%s: %q\nwant %q", name, got, example.want)
		}
	}
	closed := StructureSnapshot{Structure: Structure{Name: "Support", Plan: welcomeSeatPlan()}}
	closed.Structure.Plan.Seats[2].OpensThreads = nil
	opened := CrewMove{Crew: CrewAtWork{Crew: Crew{Name: "Shop"}}, Before: closed, After: before}
	if got := opened.LinesToSeats(holders, human)["desk"]; !strings.HasSuffix(got, "\n"+welcomeSeatOutside) {
		t.Errorf("a seat that opens to the outside: %q", got)
	}
}

func TestAnAgentIsRefusedWhatAHeldSeatLoses(t *testing.T) {
	seats := crewMovePlan(Seat{Key: "desk", Name: "Front desk"})
	agent := StructureCaller{Sessions: []int64{7}, CrewID: 4}
	mine := CrewMove{Crew: CrewAtWork{Crew: Crew{ID: 4, Name: "Shop"}, Held: map[SeatKey]int{"desk": 1}}, Before: seats}
	hidden := CrewMove{Crew: CrewAtWork{Crew: Crew{ID: 5, Name: "Bakery"}, Held: map[SeatKey]int{"desk": 1}}, Before: seats}
	for _, isConfirmed := range []bool{false, true} {
		refusal := agent.CheckCrewMoves([]CrewMove{mine, hidden}, isConfirmed)
		if refusal == nil || refusal.Code != apiv3.CodeNotOwner || !strings.Contains(refusal.Why, `(crew "Shop": "Front desk"; crews you may not see: 1)`) ||
			strings.Contains(refusal.Why, "Bakery") || !strings.Contains(refusal.WhatToDo, "the owner, who may apply it now") || len(refusal.Details[heldSeatsDetail].([]CrewHeldSeats)) != 1 {
			t.Errorf("confirmed %t: %+v", isConfirmed, refusal)
		}
	}
	mine.Crew.Held = nil
	if refusal := agent.CheckCrewMoves([]CrewMove{mine}, false); refusal != nil {
		t.Errorf("an empty seat: %s", refusal.Why)
	}
}
