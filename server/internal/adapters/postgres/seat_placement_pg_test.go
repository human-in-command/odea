package postgres_test

import (
	"errors"
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) supportTeam() int64 {
	bench.t.Helper()
	organization := bench.id(`INSERT INTO organizations (name) VALUES ('example') RETURNING id`)
	return bench.id(`INSERT INTO teams (organization_id, name, is_default) VALUES ($1, 'support', TRUE) RETURNING id`, organization)
}

func (bench *structureBench) designate(session int64) {
	bench.t.Helper()
	team := bench.supportTeam()
	messaging := postgres.NewMessagingRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	if err := messaging.UpsertTeamAvailability(bench.ctx, bench.claude, team, "both", bench.user, &session, bench.now); err != nil {
		bench.t.Fatalf("make session %d a liaison: %v", session, err)
	}
}

func TestLiaisonNeverHoldsASeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, liaison := bench.crewOf(2), bench.declare("aaaaa")
	hold := bench.seat(crew, liaison)
	bench.designate(liaison)
	bench.ended(crew, hold, domain.SeatHoldFreedByOwner)
	bench.told(liaison, 1)

	if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "desk", liaison, domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrSeatForLiaison) {
		t.Errorf("seat a liaison: %v, want a refusal", err)
	}
	action := bench.launch(liaison)
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, action, liaison, bench.now); err != nil || arrival.Lost {
		t.Errorf("a launched liaison arrives: %+v, %v", arrival, err)
	}
	bench.open(crew)

	seated := bench.declare("bbbbb")
	bench.seat(crew, seated)
	bench.handOver(liaison, seated)
	bench.open(crew)
}

func TestLaunchedLiaisonLosesItsSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, liaison := bench.crewOf(1), bench.declare("aaaaa")
	hold := bench.seat(crew, liaison)
	availability := bench.id(`INSERT INTO availabilities (agent_id, team_id, direction, granted_by) VALUES ($1, $2, 'both', $3) RETURNING id`, bench.claude, bench.supportTeam(), bench.user)
	if err := bench.launches().LinkAvailabilityLiaison(ctx, availability, liaison, bench.now); err != nil {
		t.Fatalf("link the liaison: %v", err)
	}
	bench.ended(crew, hold, domain.SeatHoldFreedByOwner)
}

func TestSeatPlacementFollowsTheRuleInBlockModePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := supportPlan("")
	plan.Seats[0].Above = "lead"
	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: 2}
	plan.Seats[0].Levels = domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert}
	underLead := 2
	lead := plan.Seats[0]
	lead.Key, lead.Name, lead.Above, lead.SessionsUnder = "lead", "Lead", "", &underLead
	lead.HeldBy = domain.PlanCount{AtMost: 1}
	plan.Seats = append(plan.Seats, lead)
	structure := bench.create(plan, nil)
	observe, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Observe", Mode: domain.CrewObserves, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create observe crew: %v", err)
	}
	block, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Block", Mode: domain.CrewBlocks, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create block crew: %v", err)
	}
	session := bench.declare("aaaaa")
	action := bench.launch(session)
	if _, err := bench.crews.HoldSeat(ctx, bench.user, observe, "desk", session, domain.SeatPlacement{}, bench.now); err != nil {
		t.Errorf("observe refuses an unknown level: %v", err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, observe, "desk", action, domain.SeatPlacement{Level: domain.CognitiveLevelMax}, bench.now); err != nil {
		t.Errorf("observe refuses a level above highest: %v", err)
	}
	if _, err := bench.crews.HoldSeat(ctx, bench.user, block, "billing", bench.declare("bbbbb"), domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrSeatNotPlanned) {
		t.Errorf("owner seats out of the plan: %v, want ErrSeatNotPlanned", err)
	}
	wantRefused := func(name string, err error) {
		t.Helper()
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses || refusal.HTTPStatus() != 409 || refusal.Why == "" || refusal.WhatToDo == "" {
			t.Errorf("%s: got %v, want 409 %s with why and what_to_do", name, err, apiv3.CodeStructureRefuses)
		}
	}
	candidate, reserveAct := bench.declare("ccccc"), bench.launch(session)
	for name, placement := range map[string]domain.SeatPlacement{
		"unknown level": {},
		"below lowest":  {Level: domain.CognitiveLevelBasic},
		"above highest": {Level: domain.CognitiveLevelMax},
	} {
		_, err := bench.crews.HoldSeat(ctx, bench.user, block, "desk", candidate, placement, bench.now)
		wantRefused("hold "+name, err)
		_, err = bench.crews.ReserveSeat(ctx, bench.user, block, "desk", reserveAct, placement, bench.now)
		wantRefused("reserve "+name, err)
	}
	standard := domain.SeatPlacement{Level: domain.CognitiveLevelStandard}
	if _, err := bench.crews.HoldSeat(ctx, bench.user, block, "desk", candidate, standard, bench.now); err != nil {
		t.Fatalf("hold valid level: %v", err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, block, "desk", reserveAct, standard, bench.now); err != nil {
		t.Fatalf("reserve valid level: %v", err)
	}
	_, err = bench.crews.HoldSeat(ctx, bench.user, block, "desk", bench.declare("ddddd"), standard, bench.now)
	wantRefused("hold past held_by and sessions_under", err)
	_, err = bench.crews.ReserveSeat(ctx, bench.user, block, "desk", bench.launch(session), standard, bench.now)
	wantRefused("reserve past held_by and sessions_under", err)
	if _, err := bench.crews.HoldSeat(ctx, bench.user, block, "desk", bench.declare("eeeee"), domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Errorf("owner bypasses limits and unknown level: %v", err)
	}
}

func TestSuccessorOfAnotherLineageLeavesTheSeatPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, seated := bench.crewOf(1), bench.declare("aaaaa")
	hold := bench.seat(crew, seated)
	former, successor := bench.declare("bbbbb"), bench.declare("ccccc")
	bench.handOver(former, successor)
	bench.handOver(seated, successor)
	bench.open(crew, seated)
	bench.close(seated, apiv3.SessionEndHandoff)
	bench.ended(crew, hold, domain.SeatHoldStopped)
}
