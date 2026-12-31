package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestAnsweredQuestionCannotBeWithdrawn(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('Answered Org', 'active') RETURNING id`)
	teamID := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Answered Team', $2) RETURNING id`, orgID, now)
	userID := one(`INSERT INTO users (login, display_name, email, state, auto_answer_threshold) VALUES ('answered-human', 'Answered Human', 'answered-human@example.test', 'active', 'from_80') RETURNING id`)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, userID)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('answered-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	human := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'answered-human', 'human', '', $3, $3) RETURNING id`, machine, userID, now)
	author := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'answered-author', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, now)

	thread := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Answered thread', $1, 'team', $2, 'open', $3, $3) RETURNING id`, author, teamID, now)
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'member', $4), ($1, $3, 'member', $4)`, thread, human, author, now)

	ask := func() int64 {
		id := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, content, options, confidences, stakes, answer_mode, created_at) VALUES ($1, $2, 'request', $3, 'Which option?', '["Yes","No"]'::jsonb, '[90,10]'::jsonb, 'none', 'any', $4) RETURNING id`, thread, teamID, author, now)
		mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, id, human)
		return id
	}
	open := ask()
	answered := ask()
	mustExec(`UPDATE messages SET answered_at = $2, answered_by = $3 WHERE id = $1`, answered, now, human)

	repo := postgres.NewMessagingRepo(pool)
	withdrawnAt := func(id int64) bool {
		t.Helper()
		var withdrawn bool
		if err := pool.QueryRow(ctx, `SELECT withdrawn_at IS NOT NULL FROM messages WHERE id = $1`, id).Scan(&withdrawn); err != nil {
			t.Fatalf("read withdrawn_at of %d: %v", id, err)
		}
		return withdrawn
	}

	if _, err := repo.WithdrawRequest(ctx, answered, author, "obsolete", now); !errors.Is(err, domain.ErrAlreadyAnswered) {
		t.Fatalf("withdraw an answered question: err = %v, want ErrAlreadyAnswered", err)
	}
	if withdrawnAt(answered) {
		t.Fatalf("an answered question must keep withdrawn_at NULL")
	}

	if _, err := repo.WithdrawRequest(ctx, open, author, "obsolete", now); err != nil {
		t.Fatalf("withdraw an open question: %v", err)
	}
	if !withdrawnAt(open) {
		t.Fatalf("an open question must be withdrawn")
	}

	_, err := repo.WithdrawRequest(ctx, open, author, "again", now)
	if !errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrAlreadyAnswered) {
		t.Fatalf("withdraw an already withdrawn question: err = %v, want ErrConflict only", err)
	}
}
