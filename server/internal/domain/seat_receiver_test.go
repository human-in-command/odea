package domain

import (
	"testing"
	"time"
)

func TestChooseSeatReceiverPrefersFewestOpenRequestsThenOldest(t *testing.T) {
	base := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	candidates := []SeatReceiverCandidate{
		{Lineage: 1, OpenRequests: 2, StartedAt: base},
		{Lineage: 2, OpenRequests: 0, StartedAt: base.Add(time.Hour)},
		{Lineage: 3, OpenRequests: 0, StartedAt: base},
	}
	got, ok := ChooseSeatReceiver(candidates)
	if !ok || got != 3 {
		t.Fatalf("ChooseSeatReceiver = %d, %v; want 3, true", got, ok)
	}
	if _, ok := ChooseSeatReceiver(nil); ok {
		t.Fatal("ChooseSeatReceiver of nobody = ok, want none")
	}
}

func TestOpenSeatsForListsOnlySeatsOpenToTheAudience(t *testing.T) {
	plan := StructurePlan{Seats: []Seat{
		{Key: "billing", Name: "Billing", Above: "top", OpensThreads: &SeatThreadOpening{OnRequestOf: []SeatThreadRequester{SeatThreadForOutside}}},
		{Key: "agents", Name: "Agents", Above: "top", OpensThreads: &SeatThreadOpening{OnRequestOf: []SeatThreadRequester{SeatThreadForOwnerAgents}}},
		{Key: "closed", Name: "Closed", Above: "top"},
		{Key: "top", Name: "Top"},
	}}
	outside := OpenSeatsFor(9, "Support", "Keep the desk", plan, PlanPartyOutside)
	if len(outside) != 1 || outside[0].Address != "crew:9/billing" || outside[0].CrewName != "Support" || outside[0].StructurePurpose != "" {
		t.Fatalf("outside listing = %+v, want only crew:9/billing", outside)
	}
	agents := OpenSeatsFor(9, "Support", "Keep the desk", plan, PlanPartyOwnerAgents)
	if len(agents) != 2 || agents[0].Seat != "agents" || agents[1].Seat != "top" || agents[0].StructurePurpose != "Keep the desk" {
		t.Fatalf("owner agents listing = %+v, want the agents seat and the top seat", agents)
	}
}

func TestChooseSeatReceiverForClimbsPastUnheldSeatsForTheOwnersAgents(t *testing.T) {
	base := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	plan := StructurePlan{Seats: []Seat{
		{Key: "desk", Name: "Desk", Above: "lead"},
		{Key: "lead", Name: "Lead", Above: "top"},
		{Key: "top", Name: "Top"},
	}}
	holds := []SeatReceiverHold{
		{Seat: "lead", Candidate: SeatReceiverCandidate{Lineage: 7, StartedAt: base}},
		{Seat: "top", Candidate: SeatReceiverCandidate{Lineage: 8, StartedAt: base}},
	}
	all := func(SeatKey) bool { return true }
	if got, ok := ChooseSeatReceiverFor(plan, "desk", holds, all); !ok || got != 7 {
		t.Fatalf("unheld desk = %d, %v; want the lead, 7", got, ok)
	}
	if got, ok := ChooseSeatReceiverFor(plan, "lead", holds, all); !ok || got != 7 {
		t.Fatalf("held lead = %d, %v; want 7", got, ok)
	}
	if _, ok := ChooseSeatReceiverFor(plan, "desk", nil, all); ok {
		t.Fatal("no holder anywhere = ok, want none")
	}
}

func TestChooseSeatReceiverForOutsideOnlyReachesAHeldOpenSeat(t *testing.T) {
	base := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	plan := StructurePlan{Seats: []Seat{
		{Key: "desk", Name: "Desk", Above: "lead"},
		{Key: "lead", Name: "Lead", Above: "top"},
		{Key: "top", Name: "Top"},
	}}
	// desk open but empty, lead held but closed to the outside, top held and open.
	openToOutside := func(key SeatKey) bool { return key == "desk" || key == "top" }
	holds := []SeatReceiverHold{
		{Seat: "lead", Candidate: SeatReceiverCandidate{Lineage: 7, StartedAt: base}},
		{Seat: "top", Candidate: SeatReceiverCandidate{Lineage: 8, StartedAt: base}},
	}
	if got, ok := ChooseSeatReceiverFor(plan, "desk", holds, openToOutside); !ok || got != 8 {
		t.Fatalf("outside past a closed held seat = %d, %v; want the open top, 8", got, ok)
	}
	closedTop := []SeatReceiverHold{{Seat: "lead", Candidate: SeatReceiverCandidate{Lineage: 7, StartedAt: base}}}
	if _, ok := ChooseSeatReceiverFor(plan, "desk", closedTop, openToOutside); ok {
		t.Fatal("no open held seat above = ok, want none: nobody receives")
	}
}

func TestChooseSeatReceiverForOutsideNeverClimbsToAClosedSeat(t *testing.T) {
	base := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	plan := StructurePlan{Seats: []Seat{
		{Key: "desk", Name: "Desk", Above: "top"},
		{Key: "top", Name: "Top"},
	}}
	holds := []SeatReceiverHold{{Seat: "top", Candidate: SeatReceiverCandidate{Lineage: 8, StartedAt: base}}}
	onlyDesk := func(key SeatKey) bool { return key == "desk" }
	if _, ok := ChooseSeatReceiverFor(plan, "desk", holds, onlyDesk); ok {
		t.Fatal("climb to a closed seat = ok, want none")
	}
}
