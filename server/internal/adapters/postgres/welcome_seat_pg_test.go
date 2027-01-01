package postgres_test

import (
	"reflect"
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestSuccessorReadsTheSameSeatPG(t *testing.T) {
	ring := pgRing(t, "v1", "a1", "")
	ctx, bench := newStructureBench(t, ring)
	sessions := postgres.NewSessionRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	plan := supportPlan("Answer the customers.")
	plan.Seats[0].Above = "lead"
	lead := plan.Seats[0]
	lead.Key, lead.Name, lead.Above, lead.Brief = "lead", "Lead", "", ""
	plan.Seats = append(plan.Seats, lead)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(plan, nil), Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create a crew: %v", err)
	}
	read := func(owner, session int64) *domain.WelcomeSeat {
		t.Helper()
		held, err := sessions.GetWelcomeSeat(ctx, owner, session)
		if err != nil {
			t.Fatalf("read the seat of %d: %v", session, err)
		}
		return held
	}

	above, seated, heir := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	for session, seat := range map[int64]domain.SeatKey{above: "lead", seated: "desk"} {
		if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, seat, session, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
			t.Fatalf("seat %d in %s: %v", session, seat, err)
		}
	}
	before := read(bench.user, seated)
	if before == nil || before.Structure != "Support" || before.Crew != "Shop" || before.Seat != "desk" || len(before.Holders["lead"]) != 1 || len(before.Holders["desk"]) != 1 {
		t.Fatalf("the seat of the holder = %+v", before)
	}
	if read(bench.user, heir) != nil || read(bench.stranger, seated) != nil {
		t.Error("a session without a seat, or the owner of another structure, reads a seat")
	}

	bench.handOver(seated, heir)
	after := read(bench.user, heir)
	if after == nil || after.Seat != before.Seat || !reflect.DeepEqual(after.Plan, before.Plan) || reflect.DeepEqual(after.Holders["desk"], before.Holders["desk"]) {
		t.Errorf("the seat of the successor = %+v, want the one of %+v", after, before)
	}
	if read(bench.user, seated) != nil {
		t.Error("the predecessor still reads the seat")
	}

	action, _ := bench.launchInto(heir, "")
	unplanned := bench.arrive(action, "ddddd")
	if read(bench.user, unplanned) != nil {
		t.Error("a session kept out of the planned seats reads a seat")
	}
}
