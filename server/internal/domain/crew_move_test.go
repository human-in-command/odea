package domain

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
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
	move.TakenOver = map[SeatKey]int{"billing": 2}
	want := map[SeatKey]string{
		"desk":    "The brief of your seat \"Front desk\" changed. This one replaces it:\nGreet for Shop.",
		"billing": `Your seat "Billing" left the structure of the crew "Shop": 2 open requests went to the seat above, and your session is being stopped.`,
		"stock":   `The brief of your seat "Stock" was removed: it no longer applies.`,
	}
	if got := move.LinesToSeats(nil, WelcomeAskHuman{}); !maps.Equal(got, want) {
		t.Errorf("lines = %q", got)
	}
	move.TakenOver = nil
	if got := move.LinesToSeats(nil, WelcomeAskHuman{})["billing"]; got != `Your seat "Billing" left the structure of the crew "Shop": your session is being stopped.` {
		t.Errorf("nobody takes its requests: %q", got)
	}
	if kept := move.KeptSeats(); !slices.Equal(kept, []SeatKey{"desk", "stock", "lead", "night"}) {
		t.Errorf("kept = %v", kept)
	}
}

func TestTheCardNamesTheHeldSeatsThatLoseSomething(t *testing.T) {
	both := crewMovePlan(Seat{Key: "desk", Name: "Front desk"}, Seat{Key: "billing", Name: "Billing"})
	held := CrewAtWork{Crew: Crew{ID: 4, Name: "Shop"}, Held: map[SeatKey]int{"billing": 1}}
	removed := CrewMove{Crew: held, Before: both, After: crewMovePlan(Seat{Key: "desk", Name: "Front desk"})}
	want := []CrewHeldSeats{{CrewID: 4, CrewName: "Shop", Seats: []CrewHeldSeat{{Key: "billing", Name: "Billing", Sessions: 1}}}}
	if got := HeldSeatsOf([]CrewMove{removed}); !reflect.DeepEqual(got, want) {
		t.Errorf("held seats = %+v", got)
	}
	if got := HeldSeatsOf([]CrewMove{{Crew: held, Before: both, IsRemoval: true}}); len(got) != 1 {
		t.Errorf("a held crew is removed = %+v", got)
	}
	empty := removed
	empty.Crew.Held = map[SeatKey]int{"desk": 2}
	if got := HeldSeatsOf([]CrewMove{empty, {Crew: held, Before: both, After: both}}); len(got) != 0 {
		t.Errorf("nobody there, or nothing removed = %+v", got)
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
