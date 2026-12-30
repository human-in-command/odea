package postgres_test

import (
	"context"
	workerports "odea/server/internal/ports/worker"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

type requestFollowupFixture struct {
	TeamID           int64
	HolderAgent      int64
	ThreadID         int64
	MessageID        int64
	StatusID         int64
	HolderSession    int64
	HolderAddress    string
	RequesterAgent   int64
	RequesterSession int64
}

func seedRequestFollowup(t *testing.T, ctx context.Context, pool *pgxpool.Pool, postedAt time.Time) requestFollowupFixture {
	t.Helper()
	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	org := one(`INSERT INTO organizations (name, state) VALUES ('Followup Org', 'active') RETURNING id`)
	team := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Followup Team', $2) RETURNING id`, org, postedAt)
	user := one(`INSERT INTO users (login, display_name, email, state) VALUES ('followup-a', 'Followup A', 'followup-a@example.test', 'active') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('followup-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, user, postedAt)
	holderAgent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'followup-holder', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, postedAt)
	askerAgent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'followup-asker', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, postedAt)
	holderSession := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fhold', 'claude-code', 'push', $2, $2) RETURNING id`, holderAgent, postedAt)
	askerSession := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fask1', 'claude-code', 'push', $2, $2) RETURNING id`, askerAgent, postedAt)
	thread := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Followup thread', $1, 'team', $2, 'open', $3, $3) RETURNING id`, askerAgent, team, postedAt)
	msg := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'request', $3, $4, 'Can you check this?', $5) RETURNING id`, thread, team, askerAgent, askerSession, postedAt)
	status := one(`INSERT INTO request_statuses (message_id, agent_id, session_id, received_at, received_mode, received_session) VALUES ($1, $2, $3, $4, 'push', $3) RETURNING id`,
		msg, holderAgent, holderSession, postedAt.Add(time.Minute))
	return requestFollowupFixture{
		TeamID:           team,
		HolderAgent:      holderAgent,
		ThreadID:         thread,
		MessageID:        msg,
		StatusID:         status,
		HolderSession:    holderSession,
		HolderAddress:    "followup-holder@followup-box#fhold",
		RequesterAgent:   askerAgent,
		RequesterSession: askerSession,
	}
}

func TestRequestFollowupCandidatesAndClaimsOnce(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	postedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	fixture := seedRequestFollowup(t, ctx, pool, postedAt)
	repo := postgres.NewWorkerRepo(pool)

	released, err := repo.RequestFollowupReleasedAt(ctx)
	if err != nil || released.IsZero() {
		t.Fatalf("release moment = %v, err = %v; want the 000131 applied_at", released, err)
	}

	candidates, err := repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates: %v", err)
	}
	cand := findRequestFollowupCandidate(t, candidates, fixture.StatusID)
	if cand.Holder.Target.SessionID != fixture.HolderSession || cand.Holder.Target.Address != fixture.HolderAddress {
		t.Errorf("holder = %+v, want session %d at %q", cand.Holder.Target, fixture.HolderSession, fixture.HolderAddress)
	}
	if cand.Holder.Ended || cand.Holder.Hibernated || cand.Successor != nil || cand.Replied || cand.HolderReminded || cand.RequesterReminded {
		t.Errorf("fresh candidate = %+v, want an open, unreminded request with no successor", cand)
	}
	if cand.Requester.SessionID != fixture.RequesterSession {
		t.Errorf("requester session = %d, want %d", cand.Requester.SessionID, fixture.RequesterSession)
	}

	excluded, err := repo.ListRequestFollowupCandidates(ctx, postedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("list candidates after release: %v", err)
	}
	for _, other := range excluded {
		if other.StatusID == fixture.StatusID {
			t.Fatalf("request posted before the release moment was listed")
		}
	}

	now := postedAt.Add(3 * time.Hour)
	var wins int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := repo.ClaimRequestFollowupReminder(ctx, fixture.StatusID, domain.RequestFollowupRoleHolder, now)
			if err != nil {
				t.Errorf("claim holder reminder: %v", err)
				return
			}
			if ok {
				atomic.AddInt32(&wins, 1)
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("concurrent holder claims won %d times, want exactly 1", wins)
	}

	candidates, err = repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates after holder claim: %v", err)
	}
	cand = findRequestFollowupCandidate(t, candidates, fixture.StatusID)
	if !cand.HolderReminded || cand.RequesterReminded {
		t.Fatalf("after holder claim: holder=%v requester=%v, want true/false", cand.HolderReminded, cand.RequesterReminded)
	}

	if ok, err := repo.ClaimRequestFollowupReminder(ctx, fixture.StatusID, domain.RequestFollowupRoleRequester, now); err != nil || !ok {
		t.Fatalf("requester claim = %v, %v; want true", ok, err)
	}
	if ok, err := repo.ClaimRequestFollowupReminder(ctx, fixture.StatusID, domain.RequestFollowupRoleRequester, now); err != nil || ok {
		t.Fatalf("second requester claim = %v, %v; want false", ok, err)
	}
	candidates, err = repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates after both claims: %v", err)
	}
	for _, other := range candidates {
		if other.StatusID == fixture.StatusID {
			t.Fatalf("request with both reminders claimed is still a candidate")
		}
	}
}

func findRequestFollowupCandidate(t *testing.T, candidates []workerports.RequestFollowupCandidate, statusID int64) workerports.RequestFollowupCandidate {
	t.Helper()
	for _, cand := range candidates {
		if cand.StatusID == statusID {
			return cand
		}
	}
	t.Fatalf("status %d not among %d candidates", statusID, len(candidates))
	return workerports.RequestFollowupCandidate{}
}

func TestRequestFollowupResolvesLastSuccessorOfHandoverChain(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	postedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	fixture := seedRequestFollowup(t, ctx, pool, postedAt)
	repo := postgres.NewWorkerRepo(pool)

	var middle, last int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
		VALUES ($1, 'fmid1', 'claude-code', 'push', $2, $2, $2, 'handoff') RETURNING id
	`, fixture.HolderAgent, postedAt).Scan(&middle); err != nil {
		t.Fatalf("seed middle session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'flast', 'claude-code', 'push', $2, $2) RETURNING id
	`, fixture.HolderAgent, postedAt).Scan(&last); err != nil {
		t.Fatalf("seed last session: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, done_at, handoff_note, requester_kind, requester_handle, successor_session_id)
		VALUES ($1, $3, 'done', $5, 'note', 'agent', 'asker', $2), ($2, $3, 'done', $5, 'note', 'agent', 'asker', $4)
	`, fixture.HolderSession, middle, fixture.HolderAgent, last, postedAt); err != nil {
		t.Fatalf("seed handoff chain: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, fixture.HolderSession, postedAt); err != nil {
		t.Fatalf("end holder: %v", err)
	}

	candidates, err := repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates: %v", err)
	}
	cand := findRequestFollowupCandidate(t, candidates, fixture.StatusID)
	if !cand.Holder.Ended {
		t.Fatalf("holder not ended")
	}
	if cand.Successor == nil || cand.Successor.Target.SessionID != last {
		t.Fatalf("successor = %+v, want the last session %d of the chain, not the ended middle one", cand.Successor, last)
	}
}

func TestRequestFollowupOpenHumanCardBlocksUntilAnswered(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	postedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	fixture := seedRequestFollowup(t, ctx, pool, postedAt)
	repo := postgres.NewWorkerRepo(pool)

	var human, card int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at)
		SELECT a.machine_id, m.owner_user_id, 'followup-human', 'human', '', $2, $2
		FROM agents a JOIN machines m ON m.id = a.machine_id
		WHERE a.id = $1
		RETURNING id
	`, fixture.HolderAgent, postedAt).Scan(&human); err != nil {
		t.Fatalf("seed human agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'Approve the change?', $5) RETURNING id
	`, fixture.ThreadID, fixture.TeamID, fixture.HolderAgent, fixture.HolderSession, postedAt.Add(time.Minute)).Scan(&card); err != nil {
		t.Fatalf("seed card: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, card, human); err != nil {
		t.Fatalf("seed card recipient: %v", err)
	}

	candidates, err := repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates: %v", err)
	}
	if cand := findRequestFollowupCandidate(t, candidates, fixture.StatusID); !cand.Holder.HumanCardAnswered {
		t.Fatalf("open human card not seen: the holder must wait")
	}

	if _, err := pool.Exec(ctx, `UPDATE messages SET answered_at = $2 WHERE id = $1`, card, postedAt.Add(2*time.Minute)); err != nil {
		t.Fatalf("answer card: %v", err)
	}
	candidates, err = repo.ListRequestFollowupCandidates(ctx, postedAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("list candidates after answer: %v", err)
	}
	if cand := findRequestFollowupCandidate(t, candidates, fixture.StatusID); cand.Holder.HumanCardAnswered {
		t.Fatalf("answered card still blocks the reminder")
	}
}
