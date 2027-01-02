package postgres_test

import (
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestCrewFillReservationConcurrencyAndReleasePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.validatedBlockingCrew(reinforcementPlan(2, 2))
	fillAction := bench.odeaReinforcementAction()

	origin := domain.StructureOrigin{
		CrewID:      crew,
		StructureID: 1,
		Version:     1,
		Kind:        domain.StructureObjectSeat,
		Key:         "lead",
		Constraint:  string(domain.SeatConstraintHeldBy),
	}
	reserved, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      fillAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "lead",
		Reinforcement: &domain.ReinforcementLaunch{Origin: origin},
	}, bench.now)
	if err != nil || reserved == nil || reserved.StructureOrigin == nil || reserved.StructureOrigin.Constraint != string(domain.SeatConstraintHeldBy) {
		t.Fatalf("reserveFillSeat = (%+v, %v)", reserved, err)
	}

	secondAction := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      secondAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "lead",
		Reinforcement: &domain.ReinforcementLaunch{Origin: origin},
	}, bench.now); !errors.Is(err, domain.ErrCrewFillNotNeeded) {
		t.Fatalf("duplicate fill reserve = %v, want ErrCrewFillNotNeeded", err)
	}

	deskSession := bench.declare("ddddd")
	bench.hold(crew, "desk", deskSession)
	welcomeSeat, err := postgres.NewSessionRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, pgRing(t, "v1", "a1", "")).GetWelcomeSeat(ctx, bench.user, deskSession)
	if err != nil || welcomeSeat == nil || welcomeSeat.PendingHolders["lead"] != 1 {
		t.Fatalf("GetWelcomeSeat pending holders = (%+v, %v), want lead=1", welcomeSeat, err)
	}

	failTime := bench.now.Add(time.Minute)
	ownerBeforeFail, err := bench.launches().UnclaimedSeatOwner(ctx, fillAction)
	if err != nil || ownerBeforeFail != bench.user {
		t.Fatalf("UnclaimedSeatOwner before CompleteAction = (%d, %v), want owner %d", ownerBeforeFail, err, bench.user)
	}
	if _, err := bench.launches().CompleteAction(ctx, fillAction, domain.ActionStateFailed, []byte(`{"detail":"spawn failed"}`), failTime); err != nil {
		t.Fatalf("CompleteAction(failed): %v", err)
	}
	if ownerAfterFail, err := bench.launches().UnclaimedSeatOwner(ctx, fillAction); err != nil || ownerAfterFail != 0 {
		t.Fatalf("UnclaimedSeatOwner after CompleteAction(failed) = (%d, %v), want 0 (freed by trigger)", ownerAfterFail, err)
	}

	retryAction := bench.odeaReinforcementAction()
	if err := bench.launches().RepeatSeatReservation(ctx, fillAction, retryAction, failTime); err != nil {
		t.Fatalf("RepeatSeatReservation: %v", err)
	}
	retried, err := bench.launches().GetActionByID(ctx, retryAction)
	if err != nil || retried.StructureOrigin == nil || retried.StructureOrigin.Constraint != string(domain.SeatConstraintHeldBy) {
		t.Fatalf("retried fill action origin = (%+v, %v)", retried.StructureOrigin, err)
	}

	failTurnTime := bench.now.Add(2 * time.Minute)
	if _, err := bench.launches().CompleteAction(ctx, retryAction, domain.ActionStateDone, []byte(`{}`), failTime.Add(time.Second)); err != nil {
		t.Fatalf("CompleteAction(done): %v", err)
	}
	ownerBeforeTurnFail, err := bench.launches().UnclaimedSeatOwner(ctx, retryAction)
	if err != nil || ownerBeforeTurnFail != bench.user {
		t.Fatalf("UnclaimedSeatOwner after CompleteAction(done) = (%d, %v), want owner %d", ownerBeforeTurnFail, err, bench.user)
	}
	if failed, err := bench.launches().FailSpawnAction(ctx, retryAction, []byte(`{"detail":"first turn failed"}`), failTurnTime); err != nil || !failed {
		t.Fatalf("FailSpawnAction = (%t, %v), want true", failed, err)
	}
	if ownerAfterTurnFail, err := bench.launches().UnclaimedSeatOwner(ctx, retryAction); err != nil || ownerAfterTurnFail != 0 {
		t.Fatalf("UnclaimedSeatOwner after FailSpawnAction = (%d, %v), want 0 (freed by trigger)", ownerAfterTurnFail, err)
	}

	finalAction := bench.odeaReinforcementAction()
	if err := bench.launches().RepeatSeatReservation(ctx, retryAction, finalAction, failTurnTime); err != nil {
		t.Fatalf("RepeatSeatReservation(final): %v", err)
	}

	leadSession := bench.declare("eeeee")
	if _, err := bench.launches().SeatLaunchedSession(ctx, finalAction, leadSession, failTurnTime); err != nil {
		t.Fatalf("SeatLaunchedSession: %v", err)
	}
	if ownerAfterClaim, err := bench.launches().UnclaimedSeatOwner(ctx, finalAction); err != nil || ownerAfterClaim != 0 {
		t.Fatalf("UnclaimedSeatOwner after SeatLaunchedSession = (%d, %v), want 0", ownerAfterClaim, err)
	}
	if err := bench.launches().EnterSeatThreads(ctx, leadSession, failTurnTime); err != nil {
		t.Fatalf("EnterSeatThreads: %v", err)
	}
	candidates, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now)
	if err != nil || len(candidates) != 0 {
		t.Fatalf("held_by fill session must never be an idle reinforcement candidate: %+v, %v", candidates, err)
	}
	origins, err := bench.crews.ListSessionLaunchOrigins(ctx, []int64{leadSession}, leadSession)
	if err != nil || origins[leadSession].Origin.Constraint != string(domain.SeatConstraintHeldBy) {
		t.Fatalf("ListSessionLaunchOrigins = (%+v, %v), want held_by", origins, err)
	}

	facts, err := bench.crews.ReadAttentionFacts(ctx, bench.user, crew, bench.now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("ReadAttentionFacts: %v", err)
	}
	foundLaunchFailed := false
	for _, hold := range facts.Holds {
		if hold.Seat == "lead" && hold.End == domain.SeatHoldLaunchFailed {
			foundLaunchFailed = true
		}
	}
	if !foundLaunchFailed {
		t.Fatalf("ReadAttentionFacts did not scan end_reason=launch_failed: %+v", facts.Holds)
	}
}
