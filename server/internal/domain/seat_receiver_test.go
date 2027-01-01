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
		{Key: "billing", Name: "Billing", OpensThreads: &SeatThreadOpening{OnRequestOf: []SeatThreadRequester{SeatThreadForOutside}}},
		{Key: "agents", Name: "Agents", OpensThreads: &SeatThreadOpening{OnRequestOf: []SeatThreadRequester{SeatThreadForOwnerAgents}}},
		{Key: "closed", Name: "Closed"},
	}}
	outside := OpenSeatsFor(9, "Support", plan, PlanPartyOutside)
	if len(outside) != 1 || outside[0].Address != "crew:9/billing" || outside[0].CrewName != "Support" {
		t.Fatalf("outside listing = %+v, want only crew:9/billing", outside)
	}
	agents := OpenSeatsFor(9, "Support", plan, PlanPartyOwnerAgents)
	if len(agents) != 1 || agents[0].Seat != "agents" {
		t.Fatalf("owner agents listing = %+v, want only the agents seat", agents)
	}
}
