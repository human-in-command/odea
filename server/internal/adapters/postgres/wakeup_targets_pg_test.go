package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func TestSelfWakeupFollowsLineageMergePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	pred, succ, other := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	shared := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, pred)
	own := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, succ)
	if shared == 0 || own == 0 || shared == own {
		t.Fatalf("unexpected initial lineages: pred=%d succ=%d", shared, own)
	}

	thread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Self wake handoff', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, succ, bench.now, bench.user)
	for _, s := range []int64{pred, succ, other} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, thread, bench.claude, s, bench.now)
	}

	due := bench.now.Add(10 * time.Minute)
	active, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID:        thread,
		Body:            "Active self wake",
		FirstFireAt:     due,
		EndsAt:          &due,
		NextFireAt:      &due,
		SetByAgent:      bench.claude,
		SetBySession:    &succ,
		SetAt:           bench.now,
		TargetLineageID: &own,
	})
	if err != nil {
		t.Fatalf("create active wakeup: %v", err)
	}
	ended, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID:        thread,
		Body:            "Ended self wake",
		FirstFireAt:     due,
		EndsAt:          &due,
		NextFireAt:      &due,
		SetByAgent:      bench.claude,
		SetBySession:    &succ,
		SetAt:           bench.now,
		TargetLineageID: &own,
	})
	if err != nil {
		t.Fatalf("create ended wakeup: %v", err)
	}
	pgExec(t, ctx, bench.pool, `
		UPDATE wakeups SET state = 'done', next_fire_at = NULL, finished_at = $2 WHERE id = $1
	`, ended.ID, bench.now)

	pgExec(t, ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, pred, bench.now)
	bench.handOver(pred, succ)

	if got := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, succ); got != shared {
		t.Fatalf("successor lineage = %d, want %d", got, shared)
	}
	if left := bench.id(`SELECT count(*) FROM session_lineages WHERE id = $1`, own); left != 0 {
		t.Fatalf("old lineage %d still exists (%d rows)", own, left)
	}
	for _, wID := range []int64{active.ID, ended.ID} {
		if target := bench.id(`SELECT COALESCE(target_lineage_id, 0) FROM wakeups WHERE id = $1`, wID); target != shared {
			t.Fatalf("wakeup %d target_lineage_id = %d, want %d", wID, target, shared)
		}
	}

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	claimed, err := worker.ClaimDueWakeups(ctx, due, 10)
	if err != nil {
		t.Fatalf("ClaimDueWakeups: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != active.ID {
		t.Fatalf("claimed = %+v, want only active wakeup %d", claimed, active.ID)
	}
	rec, err := worker.ResolveWakeupRecipients(ctx, claimed[0])
	if err != nil {
		t.Fatalf("ResolveWakeupRecipients: %v", err)
	}
	want := []workerports.WakeupRecipientTarget{{SessionID: succ, LineageID: shared}}
	if !rec.Targeted || len(rec.Targets) != 1 || rec.Targets[0] != want[0] {
		t.Fatalf("recipients = %+v, want Targeted=true Targets=%+v", rec, want)
	}
}
