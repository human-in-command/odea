package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

var waitStart = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func chainOfSeats(keys ...SeatKey) StructureSnapshot {
	var seats []Seat
	above := SeatKey("")
	for _, key := range keys {
		seats = append(seats, Seat{Key: key, Name: strings.ToUpper(string(key)), Above: above, AnswerWithin: PlanDuration(time.Hour)})
		above = key
	}
	return crewMovePlan(seats...)
}

func TestWhoAnswersForASeatAndWhen(t *testing.T) {
	top := StructureCaller{CrewID: 4, Seat: "top", Sessions: []int64{1}}
	for name, example := range map[string]struct {
		caller StructureCaller
		seat   SeatKey
		awake  bool
		asked  time.Duration
		want   apiv3.RefusalCode
	}{
		"its own seat":               {StructureCaller{CrewID: 4, Seat: "desk", Sessions: []int64{3}}, "desk", true, time.Minute, ""},
		"above, before two delays":   {top, "desk", true, 119 * time.Minute, apiv3.CodeAccessDenied},
		"above, after two delays":    {top, "desk", true, 2 * time.Hour, ""},
		"above, nobody awake":        {top, "desk", false, time.Minute, ""},
		"under":                      {StructureCaller{CrewID: 4, Seat: "desk", Sessions: []int64{3}}, "lead", true, 3 * time.Hour, apiv3.CodeAccessDenied},
		"a seat that is not awaited": {top, "lead", true, 3 * time.Hour, apiv3.CodeAlreadyDone},
		"a seat that does not exist": {top, "night", true, 3 * time.Hour, apiv3.CodeNotFound},
	} {
		wait := CrewWait{
			Move:   CrewMove{Crew: CrewAtWork{Crew: Crew{ID: 4}}, Before: chainOfSeats("top", "lead", "desk"), After: chainOfSeats("top", "lead")},
			Places: []SeatPlace{{HoldID: 30, Seat: "desk", SessionID: 3, IsAwake: example.awake}},
			Asked:  []SeatReadiness{{HoldID: 30, Seat: "desk", AskedAt: waitStart}},
		}
		refusal := wait.CheckReady(example.caller, example.seat, waitStart.Add(example.asked))
		if (refusal == nil) != (example.want == "") || (refusal != nil && refusal.Code != example.want) {
			t.Errorf("%s: %+v", name, refusal)
		}
		if name == "above, before two delays" && (refusal == nil || !strings.Contains(refusal.Why, "2027-01-04T11:00:00Z")) {
			t.Errorf("%s does not say from when: %+v", name, refusal)
		}
	}
}

func TestWhatASeatSaidStaysValidWhenItLosesNoMore(t *testing.T) {
	before := chainOfSeats("lead", "desk", "billing")
	shared := PlanThread{Key: "daily", Name: "Daily", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}, {Party: PlanPartySeat, Seat: "billing"}}}
	before.Structure.Plan.Threads = []PlanThread{shared}
	alone := shared
	alone.Participants = shared.Participants[:1]
	with := func(snapshot StructureSnapshot, threads ...PlanThread) CrewMove {
		snapshot.Structure.Plan.Threads = threads
		return CrewMove{Before: before, After: snapshot}
	}
	all, without := chainOfSeats("lead", "desk", "billing"), chainOfSeats("lead", "desk")
	removal := CrewMove{Before: before, IsRemoval: true}
	for name, example := range map[string]struct {
		first, second CrewMove
		kept          bool
		freed         int
	}{
		"the thread, then the thread":           {with(all), with(all), true, 0},
		"the thread, then one of its seats":     {with(all), with(all, alone), true, 0},
		"one of its seats, then the thread":     {with(all, alone), with(all), false, 0},
		"a seat that shares a thread, then out": {with(all, alone), with(without, alone), false, 0},
		"out, then only the thread":             {with(without), with(all), true, 0},
		"the crew goes, then the seat stops":    {removal, with(without), true, 0},
		"the seat stops, then the crew goes":    {with(without), removal, true, 0},
		"out, then nothing":                     {with(without), with(all, shared), false, 1},
	} {
		wait := CrewWait{Move: example.first, Asked: []SeatReadiness{{HoldID: 9, Seat: "billing", AskedAt: waitStart, ReadyAt: &waitStart}}}
		if kept := wait.AskedStillValid(example.second); (len(kept) == 1) != example.kept {
			t.Errorf("%s: kept %+v", name, kept)
		}
		if freed := wait.SeatsNoLongerAsked(example.second); len(freed) != example.freed {
			t.Errorf("%s: freed %v", name, freed)
		}
	}
}

func TestASeatIsToldAgainWhenWhatItLosesChanges(t *testing.T) {
	before := chainOfSeats("lead", "desk")
	daily := PlanThread{Key: "daily", Name: "Daily", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}, {Party: PlanPartySeat, Seat: "lead"}}}
	before.Structure.Plan.Threads = []PlanThread{daily}
	kept, alone := chainOfSeats("lead", "desk"), chainOfSeats("lead", "desk")
	daily.Participants = daily.Participants[:1]
	alone.Structure.Plan.Threads = []PlanThread{daily}
	crew := CrewAtWork{Crew: Crew{ID: 4, Name: "Shop"}}
	former := CrewMove{Crew: crew, Before: before, After: kept}
	for name, example := range map[string]struct {
		next    CrewMove
		readyAt *time.Time
		want    string
	}{
		"the same":                {former, nil, ""},
		"less, not ready yet":     {CrewMove{Crew: crew, Before: before, After: alone}, nil, `the seat "LEAD" leaves the thread "Daily". Finish what is in progress, then run: odea crew ready 4.`},
		"less, already ready":     {CrewMove{Crew: crew, Before: before, After: alone}, &waitStart, "nothing more to do."},
		"the crew goes, not seat": {CrewMove{Crew: crew, Before: before, IsRemoval: true}, nil, "The crew is being dissolved:"},
	} {
		wait := CrewWait{
			Move: example.next, Places: []SeatPlace{{HoldID: 30, Seat: "desk", SessionID: 3, IsAwake: true}},
			Asked: []SeatReadiness{{HoldID: 30, Seat: "desk", AskedAt: waitStart, ReadyAt: example.readyAt}},
		}
		places := wait.PlacesToTellAgain(former)
		if len(places) != min(len(example.want), 1) {
			t.Errorf("%s: told %+v", name, places)
			continue
		}
		for _, place := range places {
			if line := wait.LineToTellAgain(place, false); !strings.Contains(line, example.want) {
				t.Errorf("%s: %q", name, line)
			}
		}
	}
}

func TestTheSeatAboveIsPromisedOnlyWhenSomeoneHoldsIt(t *testing.T) {
	wait := CrewWait{Move: CrewMove{Before: chainOfSeats("lead", "desk"), After: chainOfSeats("lead")}, Places: []SeatPlace{{HoldID: 30, Seat: "desk", SessionID: 3}}}
	if line := wait.LineToAsk("desk", true); strings.Contains(line, "go to a seat above") || !strings.Contains(line, "answer them first") {
		t.Errorf("nobody above: %q", line)
	}
	wait.Places = append(wait.Places, SeatPlace{HoldID: 31, Seat: "lead", SessionID: 4})
	onlyApproved := "Those from before a thread was linked only go to a seat approved to read that past: answer them first."
	for _, hasPastRequests := range []bool{false, true} {
		line := wait.LineToAsk("desk", hasPastRequests)
		if !strings.Contains(line, "your open requests go to a seat above.") || strings.Contains(line, onlyApproved) != hasPastRequests {
			t.Errorf("someone above, requests from before a link %v: %q", hasPastRequests, line)
		}
	}
}

func TestANeighbourSaidItForTheWholeSeat(t *testing.T) {
	before := chainOfSeats("lead", "desk")
	before.Structure.Plan.Threads = []PlanThread{{Key: "daily", Name: "Daily", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}}}}
	wait := CrewWait{
		Move:   CrewMove{Before: before, After: chainOfSeats("lead", "desk")},
		Places: []SeatPlace{{HoldID: 31, Seat: "desk", SessionID: 4, IsAwake: true}},
		Asked:  []SeatReadiness{{HoldID: 30, Seat: "desk", AskedAt: waitStart, ReadyAt: &waitStart}},
	}
	if seats := wait.Seats(); len(seats) != 1 || seats[0].Ready != 1 || seats[0].Expected != 1 || !wait.IsOver() || len(wait.PlacesToAsk()) != 0 {
		t.Errorf("a neighbour whose session left = %+v", seats)
	}
	wait.Move.After = chainOfSeats("lead")
	if wait.IsOver() || len(wait.PlacesToAsk()) != 1 {
		t.Errorf("a removed seat is awaited from every session: %+v", wait.Seats())
	}
}

func TestTheWorkOfARemovedSeatGoesToTheFirstHeldSeatAbove(t *testing.T) {
	move := CrewMove{Before: chainOfSeats("top", "lead", "desk", "billing"), After: chainOfSeats("top", "lead")}
	place := func(hold int64, seat SeatKey, open int) SeatPlaceLoad {
		return SeatPlaceLoad{SeatPlace: SeatPlace{HoldID: hold, Seat: seat, SessionID: hold}, OpenRequests: open}
	}
	for name, example := range map[string]struct {
		loads []SeatPlaceLoad
		want  []int64
	}{
		"the seat above goes too": {[]SeatPlaceLoad{place(1, "top", 0), place(2, "desk", 0), place(3, "lead", 2)}, []int64{3, 1}},
		"the least loaded":        {[]SeatPlaceLoad{place(1, "lead", 2), place(2, "lead", 1), place(3, "lead", 1)}, []int64{2, 3, 1}},
		"an empty seat":           {[]SeatPlaceLoad{place(1, "top", 5)}, []int64{1}},
		"nobody":                  {[]SeatPlaceLoad{place(1, "desk", 0)}, nil},
	} {
		var holds []int64
		for _, receiver := range move.ReceiversOf("billing", example.loads) {
			holds = append(holds, receiver.HoldID)
		}
		if !slices.Equal(holds, example.want) {
			t.Errorf("%s: %v, want %v", name, holds, example.want)
		}
	}
	if stopped := move.SeatsToStop(); !slices.Equal(stopped, []SeatKey{"desk", "billing"}) || move.SeatToCountFor("billing") != "lead" {
		t.Errorf("stopped = %v", stopped)
	}
	move.After, move.IsRemoval = StructureSnapshot{}, true
	if stopped := move.SeatsToStop(); !slices.Equal(stopped, []SeatKey{"top", "lead", "desk", "billing"}) {
		t.Errorf("a removed crew stops %v, want all seats", stopped)
	}
}
