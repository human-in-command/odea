package postgres_test

import (
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestTheLoadOfTheSeatsUnderAnotherPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, lead := bench.team(), bench.declare("aaaaa")
	busy, heir, idle := bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", busy)
	bench.hold(crew, "desk", idle)
	bench.hold(bench.team(), "desk", bench.declare("eeeee"))

	later := bench.now.Add(time.Minute)
	thread := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	write := func(kind string) int64 {
		t.Helper()
		return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			VALUES ($1, $2, $3, $4, $5, 'please', $6) RETURNING id`, thread, bench.user, kind, bench.claude, lead, later)
	}
	first := write("message")
	for _, member := range []int64{lead, busy} {
		bench.id(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, $3, 'member', $4, $5) RETURNING id`, thread, bench.claude, member, bench.now, first+1)
	}
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, write("request"), bench.claude, busy)

	check := func(step string) {
		t.Helper()
		loads, err := bench.crews.ListSeatLoads(ctx, crew, []domain.SeatKey{"desk"})
		want := map[domain.SeatKey][]domain.SeatHolderLoad{"desk": {
			{Session: "web-claude@laptop#bbbbb", OpenRequests: 1, Load: domain.WelcomeSeatLoad{Received: 1, Others: 1}},
			{Session: "web-claude@laptop#ddddd"},
		}}
		if err != nil || !reflect.DeepEqual(loads, want) {
			t.Errorf("%s: loads = %+v, %v, want %+v", step, loads, err, want)
		}
	}
	check("before the handoff")
	bench.handOver(busy, heir)
	check("after the handoff, which passes the code on")
	if none, err := bench.crews.ListSeatLoads(ctx, crew, nil); err != nil || len(none) != 0 {
		t.Errorf("no seat asked: %+v, %v", none, err)
	}
}
