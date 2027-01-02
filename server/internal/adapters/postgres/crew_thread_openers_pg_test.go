package postgres_test

import (
	"slices"
	"testing"

	"odea/server/internal/domain"
)

func (bench *structureBench) aboveOpener(thread int64, want ...domain.SeatKey) {
	bench.t.Helper()
	origin, isFound, err := bench.crews.FindCrewThread(bench.ctx, thread)
	if err != nil || !isFound || !slices.Equal(origin.AboveOpener, want) || origin.End.Kind != domain.PlanThreadEndsAfterAnswer {
		bench.t.Errorf("above the opener of thread %d = %v, %t, %v, want %v", thread, origin.AboveOpener, isFound, err, want)
	}
}

func TestALostSeatLeavesItsThreadsToTheLastSeatAboveItPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := func(above domain.SeatKey) domain.StructurePlan {
		drawn := supportPlan("")
		first, second, desk := drawn.Seats[0], drawn.Seats[0], drawn.Seats[0]
		first.Key, first.Name, second.Key, second.Name, second.Above, desk.Above = "first", "First lead", "second", "Second lead", "first", above
		drawn.Seats, drawn.Threads[0].Documents = []domain.Seat{first, second}, nil
		drawn.Threads[0].Participants = []domain.PlanParticipant{
			{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
			{Party: domain.PlanPartySeat, Seat: "first", Entry: domain.PlanParticipantPresent, WokenByAll: true},
			{Party: domain.PlanPartySeat, Seat: "second", Entry: domain.PlanParticipantPresent, WokenByAll: true},
		}
		if above == "" {
			return drawn
		}
		desk.OpensThreads = &domain.SeatThreadOpening{Total: &domain.PlanCount{Unlimited: true}, Templates: []domain.SeatThreadTemplate{{Template: "task"}}}
		drawn.Seats = append(drawn.Seats, desk)
		member := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: true}
		drawn.Threads[0].Participants = append(drawn.Threads[0].Participants, member)
		drawn.Templates = []domain.PlanThread{{
			Key: "task", Name: "Task", Goal: "One task of {name}", Participants: []domain.PlanParticipant{member, {Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}},
			End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsAfterAnswer, Owner: true},
		}}
		return drawn
	}
	opening := bench.create(plan("first"), nil)
	crew, err := bench.crews.CreateCrew(bench.ctx, bench.user, domain.Crew{StructureID: opening, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create the crew: %v", err)
	}
	thread := bench.personal()
	if err := bench.crews.RecordCrewThread(bench.ctx, domain.CrewThreadOrigin{
		ThreadID: thread, CrewID: crew, StructureID: opening, Version: 1, Kind: domain.StructureObjectTemplate, Key: "task", OpenedBy: "desk",
	}); err != nil {
		t.Fatalf("record the thread: %v", err)
	}
	bench.aboveOpener(thread, "first")
	bench.follow(crew, bench.create(plan("second"), nil))
	bench.aboveOpener(thread, "second", "first")
	bench.follow(crew, bench.create(plan(""), nil))
	bench.aboveOpener(thread, "second", "first")
}
