package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDepositedHandoffSurvivesInvoluntaryStopAndRelaysPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, desk, bench.now)
	thread := bench.thread("work", desk, desk, peer)
	reqMsg := bench.id(`INSERT INTO messages (thread_id, author_agent, author_session, kind, content, owner_user_id, created_at)
		VALUES ($1, $2, $3, 'request', 'Handle ticket', $4, $5) RETURNING id`, thread, bench.claude, peer, bench.user, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, reqMsg, bench.claude, desk)

	handoffs := bench.launches()
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "carry on from here", bench.now); err != nil {
		t.Fatalf("keep note: %v", err)
	}

	if _, err := bench.sessionRepo().CloseSession(ctx, desk, apiv3.SessionEndSessionLeft, bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("close session involuntarily: %v", err)
	}
	survived, err := handoffs.GetHandoffByID(ctx, created.ID)
	if err != nil || survived.State != domain.HandoffStateNote || survived.HandoffNote != "carry on from here" || survived.DepositedAt == nil {
		t.Fatalf("handoff after involuntary stop = %+v, %v", survived, err)
	}
	if cancelled := bench.id(`SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND event_data->'handoff'->>'stage' = $2`,
		thread, domain.HandoffLineStageSuccessorCancelled); cancelled != 0 {
		t.Errorf("involuntary stop posted %d cancelled lines, want 0", cancelled)
	}
	if inThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, desk); inThread != 1 {
		t.Errorf("predecessor removed from thread: count = %d, want 1", inThread)
	}
	if openReq := bench.id(`SELECT COUNT(*) FROM request_statuses WHERE message_id = $1 AND session_id = $2 AND closed_at IS NULL`, reqMsg, desk); openReq != 1 {
		t.Errorf("open request closed prematurely: count = %d, want 1", openReq)
	}
	if openHold := bench.id(`SELECT COUNT(*) FROM seat_holds WHERE crew_id = $1 AND seat_key = 'desk' AND ended_at IS NULL`, crew); openHold != 1 {
		t.Errorf("seat hold ended prematurely: count = %d, want 1", openHold)
	}

	workerRepo := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	active, err := workerRepo.ListActiveHandoffs(ctx)
	if err != nil || len(active) != 1 || !active[0].SessionEnded || active[0].SessionEndReason != apiv3.SessionEndSessionLeft || !active[0].NoteDeposited {
		t.Fatalf("ListActiveHandoffs = %+v, %v", active, err)
	}
	presence, err := workerRepo.ListThreadPresenceFacts(ctx, thread)
	if err != nil || len(presence) != 1 || !hasLiveSession(presence[0].Facts.Sessions) {
		t.Fatalf("ListThreadPresenceFacts = %+v, %v (expected live waiting handoff)", presence, err)
	}

	launchAct, err := handoffs.CreateAction(ctx, domain.Action{
		Type: domain.ActionTypeSessionSpawn, TargetSessionID: &desk, RequesterKind: domain.RequesterKindAgent,
		RequesterAgentID: &bench.claude, RequesterSessionID: &desk, RequesterHandle: "claude@m",
		State: domain.ActionStateRequested, RequestedAt: bench.now.Add(2 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create launch action: %v", err)
	}
	if _, err := handoffs.UpdateHandoffNoteAndLaunch(ctx, created.ID, "carry on from here", launchAct.ID, bench.now.Add(2*time.Minute)); err != nil {
		t.Fatalf("launch waiting handoff: %v", err)
	}
	successor := bench.declare("ccccc")
	done, transferred, err := handoffs.CompleteHandoffAttachment(ctx, created.ID, desk, bench.claude, successor,
		"handoff: relay completed", []byte(`{"cause":"handoff","handoff":{"predecessor":"a","successor":"b"}}`), bench.now.Add(3*time.Minute))
	if err != nil || !done || len(transferred) != 1 || transferred[0].ThreadID != thread {
		t.Fatalf("CompleteHandoffAttachment = (%v, %+v, %v)", done, transferred, err)
	}
	if succInThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, successor); succInThread != 1 {
		t.Errorf("successor not transferred to thread: count = %d", succInThread)
	}
	if succReq := bench.id(`SELECT COUNT(*) FROM request_statuses WHERE message_id = $1 AND session_id = $2 AND closed_at IS NULL`, reqMsg, successor); succReq != 1 {
		t.Errorf("open request not transferred to successor: count = %d", succReq)
	}
	if succHold := bench.id(`SELECT COUNT(*) FROM seat_holds h JOIN sessions s ON s.lineage_id = h.lineage_id WHERE h.crew_id = $1 AND h.seat_key = 'desk' AND h.ended_at IS NULL AND s.id = $2`, crew, successor); succHold != 1 {
		t.Errorf("seat hold not inherited by successor: count = %d", succHold)
	}
}

func TestDepositedHandoffSurvivesIdleExpiryPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	thread := bench.thread("work", desk, desk, peer)
	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "carry on", bench.now); err != nil {
		t.Fatalf("keep note: %v", err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, desk, bench.now.Add(-24*time.Hour))
	workerRepo := postgres.NewWorkerRepo(bench.pool)
	expired, err := workerRepo.ExpireIdleSessions(ctx, bench.now.Add(-time.Hour), nil, bench.now.Add(time.Minute))
	if err != nil || len(expired) != 1 || expired[0].SessionID != desk {
		t.Fatalf("ExpireIdleSessions = %+v, %v", expired, err)
	}
	removedThreads, err := workerRepo.RemoveExpiredSessionFromThreads(ctx, expired[0], bench.now.Add(time.Minute))
	if err != nil || len(removedThreads) != 0 {
		t.Fatalf("RemoveExpiredSessionFromThreads = (%v, %v), want preserved", removedThreads, err)
	}
	if inThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, desk); inThread != 1 {
		t.Errorf("expired session with deposited handoff removed from thread: %d", inThread)
	}
}

func TestDepositedHandoffCancelledOnceOnVoluntaryStopAndTokenRevokedPG(t *testing.T) {
	for _, endReason := range []apiv3.SessionEndReason{
		apiv3.SessionEndStopRequested,
		apiv3.SessionEndTokenRevoked,
	} {
		t.Run(string(endReason), func(t *testing.T) {
			ctx, bench := newObservingBench(t)
			desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
			crew := bench.team()
			pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
				SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, desk, bench.now)
			thread := bench.thread("work", desk, desk, peer)
			handoffs := postgres.NewOrchestrationRepo(bench.pool)
			due := bench.now.Add(time.Hour)
			created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
				SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
				RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
			})
			if err != nil {
				t.Fatalf("create handoff: %v", err)
			}
			if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "carry on", bench.now); err != nil {
				t.Fatalf("keep note: %v", err)
			}
			if _, err := postgres.NewSessionRepo(bench.pool).CloseSession(ctx, desk, endReason, bench.now.Add(time.Minute)); err != nil {
				t.Fatalf("CloseSession(%s): %v", endReason, err)
			}
			cancelledLines := bench.id(`SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND event_data->'handoff'->>'stage' = $2`,
				thread, domain.HandoffLineStageSuccessorCancelled)
			if cancelledLines != 1 {
				t.Errorf("cancelled lines = %d, want 1", cancelledLines)
			}
			if inThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, desk); inThread != 0 {
				t.Errorf("ended session left in thread: %d", inThread)
			}
			if openHold := bench.id(`SELECT COUNT(*) FROM seat_holds WHERE crew_id = $1 AND seat_key = 'desk' AND ended_at IS NULL`, crew); openHold != 0 {
				t.Errorf("seat hold not freed: %d", openHold)
			}
		})
	}
}

func TestSurvivingHandoffCancelledOnRevokeMachinePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, desk, bench.now)
	thread := bench.thread("work", desk, desk, peer)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET mandate_mode = 'fixed', mandate_holder = $2, mandate_session = $3 WHERE id = $1`, thread, bench.claude, desk)
	reqMsg := bench.id(`INSERT INTO messages (thread_id, author_agent, author_session, kind, content, owner_user_id, created_at)
		VALUES ($1, $2, $3, 'request', 'Handle ticket', $4, $5) RETURNING id`, thread, bench.claude, peer, bench.user, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, reqMsg, bench.claude, desk)

	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "surviving note", bench.now); err != nil {
		t.Fatalf("keep note: %v", err)
	}
	if _, err := postgres.NewSessionRepo(bench.pool).CloseSession(ctx, desk, apiv3.SessionEndSessionLeft, bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("involuntary close: %v", err)
	}

	if _, err := postgres.NewUIRepo(bench.pool).RevokeMachine(ctx, bench.machine, bench.now.Add(2*time.Minute), "alice", "compromised"); err != nil {
		t.Fatalf("RevokeMachine: %v", err)
	}
	after, err := handoffs.GetHandoffByID(ctx, created.ID)
	if err != nil || after.State != domain.HandoffStateAbandoned {
		t.Fatalf("handoff after RevokeMachine = %+v, %v, want abandoned", after, err)
	}
	if openHold := bench.id(`SELECT COUNT(*) FROM seat_holds WHERE crew_id = $1 AND seat_key = 'desk' AND ended_at IS NULL`, crew); openHold != 0 {
		t.Errorf("seat hold survived RevokeMachine: %d", openHold)
	}
	if inThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, desk); inThread != 0 {
		t.Errorf("dead session left in thread after RevokeMachine: %d", inThread)
	}
	if mandateLeft := bench.id(`SELECT COUNT(*) FROM threads WHERE id = $1 AND mandate_session IS NOT NULL`, thread); mandateLeft != 0 {
		t.Errorf("mandate not lifted after RevokeMachine: %d", mandateLeft)
	}
	if cancelledLines := bench.id(`SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND event_data->'handoff'->>'stage' = $2`,
		thread, domain.HandoffLineStageSuccessorCancelled); cancelledLines != 1 {
		t.Errorf("cancelled lines = %d, want 1", cancelledLines)
	}
}

func TestSurvivingHandoffAbandonedLaterCleansThreadsPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, desk, bench.now)
	thread := bench.thread("work", desk, desk, peer)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET mandate_mode = 'fixed', mandate_holder = $2, mandate_session = $3 WHERE id = $1`, thread, bench.claude, desk)
	reqMsg := bench.id(`INSERT INTO messages (thread_id, author_agent, author_session, kind, content, owner_user_id, created_at)
		VALUES ($1, $2, $3, 'request', 'Handle ticket', $4, $5) RETURNING id`, thread, bench.claude, peer, bench.user, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, reqMsg, bench.claude, desk)

	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "surviving note", bench.now); err != nil {
		t.Fatalf("keep note: %v", err)
	}
	if _, err := postgres.NewSessionRepo(bench.pool).CloseSession(ctx, desk, apiv3.SessionEndSessionLeft, bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("involuntary close: %v", err)
	}
	if ok, err := handoffs.AbandonHandoff(ctx, created.ID, domain.HandoffAbandonLaunchFailed, "no capacity", bench.now.Add(2*time.Minute)); err != nil || !ok {
		t.Fatalf("AbandonHandoff = (%v, %v)", ok, err)
	}
	if openHold := bench.id(`SELECT COUNT(*) FROM seat_holds WHERE crew_id = $1 AND seat_key = 'desk' AND ended_at IS NULL`, crew); openHold != 0 {
		t.Errorf("seat hold not freed on abandon: %d", openHold)
	}
	if inThread := bench.id(`SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, desk); inThread != 0 {
		t.Errorf("dead session left in thread after abandon: %d", inThread)
	}
	if mandateLeft := bench.id(`SELECT COUNT(*) FROM threads WHERE id = $1 AND mandate_session IS NOT NULL`, thread); mandateLeft != 0 {
		t.Errorf("mandate not lifted on abandon: %d", mandateLeft)
	}
	if openReq := bench.id(`SELECT COUNT(*) FROM request_statuses WHERE message_id = $1 AND session_id = $2 AND closed_at IS NULL`, reqMsg, desk); openReq != 0 {
		t.Errorf("open request left unclosed on abandon: %d", openReq)
	}
}

func hasLiveSession(sessions []domain.SessionPresence) bool {
	for _, s := range sessions {
		if s.Live {
			return true
		}
	}
	return false
}
