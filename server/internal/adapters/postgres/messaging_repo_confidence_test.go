package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

// TestCreateMessageRecordsCardConfidenceAndSessionProject checks that a card keeps its
// confidences and stakes, and that project_id is copied from the posting session's
// repository only when the domain asks for it. Nothing is guessed for a session
// without a repository.
func TestCreateMessageRecordsCardConfidenceAndSessionProject(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	userID := seedID(`INSERT INTO users (login, display_name, email, state) VALUES ('conf-owner', 'Conf Owner', 'conf@example.test', 'active') RETURNING id`)
	machID := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('conf-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'conf-agent', 'claude-code', 'repo-conf', $2, $2) RETURNING id`, machID, now)
	repoID := seedID(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, status, current_version) VALUES ($1, 'example.test/conf/app', 'conf-app', 'active', 0) RETURNING id`, userID)
	accID := seedID(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', 'Claude', 'subscription', 'conf-k1', 'paid') RETURNING id`, userID)
	withRepo := seedID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model, started_at, last_seen_at, repository_id)
		VALUES ($1, 'conf01', 'claude-code', 'push', $2, 'claude-sonnet-5-5', $3, $3, $4) RETURNING id`, agentID, accID, now, repoID)
	withoutRepo := seedID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model, started_at, last_seen_at)
		VALUES ($1, 'conf02', 'claude-code', 'push', $2, 'claude-sonnet-5-5', $3, $3) RETURNING id`, agentID, accID, now)
	threadID := seedID(`INSERT INTO threads (subject, created_by, scope, owner_user_id, created_at, last_activity_at)
		VALUES ('Confidence thread', $1, 'personal', $2, $3, $3) RETURNING id`, agentID, userID, now)

	repo := postgres.NewMessagingRepo(pool)
	create := func(session int64, storeProject bool, confidences []int, stakes apiv3.CardStakes) int64 {
		t.Helper()
		m, err := repo.CreateMessage(ctx, domain.Message{
			ThreadID:           threadID,
			OwnerUserID:        &userID,
			Kind:               domain.MessageKindRequest,
			AuthorAgent:        &agentID,
			AuthorSession:      &session,
			Content:            "The problem: a choice.",
			Confidences:        confidences,
			Stakes:             stakes,
			ProjectFromSession: storeProject,
			CreatedAt:          now,
		})
		if err != nil {
			t.Fatalf("create message: %v", err)
		}
		return m.ID
	}
	// stored reads back what the row holds: project_id, stakes, and whether confidences equal want.
	stored := func(id int64) (project *int64, stakes *string, confidencesMatch *bool) {
		t.Helper()
		if err := pool.QueryRow(ctx,
			`SELECT project_id, stakes, confidences = '[96,3]'::jsonb FROM messages WHERE id = $1`, id,
		).Scan(&project, &stakes, &confidencesMatch); err != nil {
			t.Fatalf("read message %d: %v", id, err)
		}
		return project, stakes, confidencesMatch
	}

	t.Run("card with confidence stores the session project", func(t *testing.T) {
		id := create(withRepo, true, []int{96, 3}, apiv3.CardStakesNone)
		project, stakes, match := stored(id)
		if project == nil || *project != repoID {
			t.Fatalf("project_id = %v, want %d", project, repoID)
		}
		if stakes == nil || *stakes != "none" {
			t.Fatalf("stakes = %v, want none", stakes)
		}
		if match == nil || !*match {
			t.Fatal("confidences were not stored as [96,3]")
		}
	})

	t.Run("card without confidence stores nothing", func(t *testing.T) {
		id := create(withRepo, false, nil, "")
		project, stakes, match := stored(id)
		if project != nil || stakes != nil || match != nil {
			t.Fatalf("card without flags stored project=%v stakes=%v confidences=%v", project, stakes, match)
		}
	})

	t.Run("session without repository stores no project", func(t *testing.T) {
		id := create(withoutRepo, true, []int{96, 3}, apiv3.CardStakesOther)
		project, stakes, _ := stored(id)
		if project != nil {
			t.Fatalf("project_id = %d for a session without repository, want none", *project)
		}
		if stakes == nil || *stakes != "other" {
			t.Fatalf("stakes = %v, want other", stakes)
		}
	})
}
