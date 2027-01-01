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
