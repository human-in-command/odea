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
	if got := move.LinesToSeats(); !maps.Equal(got, want) {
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
	refusal := CheckCrewMoves([]CrewMove{removed}, false)
	if refusal == nil || refusal.Code != apiv3.CodeConfirmationRequired || !strings.Contains(refusal.Why, `crew "Shop": "Billing"`) {
		t.Errorf("refusal = %+v", refusal)
	}
	want := []CrewHeldSeats{{CrewID: 4, CrewName: "Shop", Seats: []CrewHeldSeat{{Key: "billing", Name: "Billing", Sessions: 1}}}}
	if refusal != nil && !reflect.DeepEqual(refusal.Details["held_seats"], want) {
		t.Errorf("held seats = %+v", refusal.Details["held_seats"])
	}
	if refusal := CheckCrewMoves([]CrewMove{{Crew: held, Before: both}}, false); refusal == nil {
		t.Error("a held crew is removed without a confirmation")
	}
	empty := removed
	empty.Crew.Held = map[SeatKey]int{"desk": 2}
	for name, moves := range map[string][]CrewMove{"nobody there": {empty}, "nothing removed": {{Crew: held, Before: both, After: both}}, "no crew": nil} {
		if refusal := CheckCrewMoves(moves, false); refusal != nil {
			t.Errorf("%s: %s", name, refusal.Why)
		}
	}
	if refusal := CheckCrewMoves([]CrewMove{removed}, true); refusal != nil {
		t.Errorf("confirmed: %s", refusal.Why)
	}
}
