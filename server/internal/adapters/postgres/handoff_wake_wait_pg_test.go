package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestHibernatedWakeWaitLifecyclePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	sleeper, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	threadA := bench.thread("work-a", sleeper, sleeper, peer)
	threadB := bench.thread("work-b", sleeper, sleeper, peer)

	repo := postgres.NewOrchestrationRepo(bench.pool)
	var handoffID int64
	if err := bench.pool.QueryRow(ctx, `
		INSERT INTO handoffs (
			session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, handoff_note, trigger_kind, deposited_at
		) VALUES ($1, $2, 'hibernated', 'operator', 'owner', $3, 'note', 'hibernate', $4)
		RETURNING id
	`, sleeper, bench.claude, bench.user, bench.now).Scan(&handoffID); err != nil {
		t.Fatalf("seed hibernated handoff: %v", err)
	}

	changed, err := repo.RecordHibernatedWakeWait(ctx, handoffID, domain.WakeWaitNoCredit, threadA, bench.now)
	if err != nil || !changed {
		t.Fatalf("first RecordHibernatedWakeWait = (%v, %v), want (true, nil)", changed, err)
	}
	changed, err = repo.RecordHibernatedWakeWait(ctx, handoffID, domain.WakeWaitNoCredit, threadA, bench.now.Add(time.Minute))
	if err != nil || changed {
		t.Fatalf("duplicate RecordHibernatedWakeWait = (%v, %v), want (false, nil)", changed, err)
	}
	changed, err = repo.RecordHibernatedWakeWait(ctx, handoffID, domain.WakeWaitSeatLevels, threadA, bench.now.Add(2*time.Minute))
	if err != nil || !changed {
		t.Fatalf("cause update RecordHibernatedWakeWait = (%v, %v), want (true, nil)", changed, err)
	}

	waiting, err := repo.ListWaitingHibernatedHandoffs(ctx, bench.user, 10)
	if err != nil || len(waiting) != 1 || waiting[0].HandoffID != handoffID || waiting[0].WakeThreadID != threadA || waiting[0].Cause != domain.WakeWaitSeatLevels {
		t.Fatalf("ListWaitingHibernatedHandoffs = (%+v, %v)", waiting, err)
	}

	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'closed' WHERE id = $1`, threadA)
	waiting, err = repo.ListWaitingHibernatedHandoffs(ctx, 0, 10)
	if err != nil || len(waiting) != 1 || waiting[0].WakeThreadID != 0 {
		t.Fatalf("after closing origin threadA (threadB=%d still open): %+v, %v (want WakeThreadID=0)", threadB, waiting, err)
	}

	claimed, err := repo.ClaimHibernatedHandoffForLaunch(ctx, handoffID, bench.now.Add(15*time.Minute))
	if err != nil || claimed.WakeWaitCause != "" || claimed.WakeWaitingSince != nil || claimed.WakeThreadID != nil {
		t.Fatalf("ClaimHibernatedHandoffForLaunch left wake wait set: %+v, %v", claimed, err)
	}
	waiting, err = repo.ListWaitingHibernatedHandoffs(ctx, 0, 10)
	if err != nil || len(waiting) != 0 {
		t.Fatalf("waiting after claim = (%+v, %v), want empty", waiting, err)
	}
}
