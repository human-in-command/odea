package postgres_test

import (
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func (bench *structureBench) requestIn(state string, session int64, done bool) {
	bench.t.Helper()
	thread := bench.id(`INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, state, scope, owner_user_id)
		VALUES ('Seat load', $1, $2, $3, $3, $4, 'personal', $5) RETURNING id`, bench.claude, session, bench.now, state, bench.user)
	message := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'request', $3, 'Check the door', $4) RETURNING id`, thread, bench.user, bench.claude, bench.now)
	var doneAt any
	if done {
		doneAt = bench.now
	}
	pgExec(bench.t, bench.ctx, bench.pool, `INSERT INTO request_statuses (message_id, agent_id, session_id, done_at) VALUES ($1, $2, $3, $4)`,
		message, bench.claude, session, doneAt)
}

func TestSeatReceiverHoldsCountOnlyOpenRequestsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crew("Shop")
	busy, idle := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", busy)
	bench.hold(crew, "desk", idle)

	bench.requestIn("open", busy, false)
	bench.requestIn("open", busy, false)
	bench.requestIn("open", busy, true)
	bench.requestIn("archived", busy, false)

	repo := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	holds, err := repo.ReadSeatReceiverHolds(ctx, crew)
	if err != nil {
		t.Fatalf("read the holders: %v", err)
	}
	if len(holds) != 2 {
		t.Fatalf("holders = %+v, want 2", holds)
	}
	loads := map[int64]int{}
	for _, hold := range holds {
		if hold.Seat != "desk" {
			t.Errorf("seat = %q, want desk", hold.Seat)
		}
		loads[hold.Candidate.Lineage] = hold.Candidate.OpenRequests
	}
	if got := loads[bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, busy)]; got != 2 {
		t.Errorf("open requests of the busy holder = %d, want 2", got)
	}
	if got := loads[bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, idle)]; got != 0 {
		t.Errorf("open requests of the idle holder = %d, want 0", got)
	}
}
