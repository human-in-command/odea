package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestAnsweredQuestionSettlesForEveryRecipient(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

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

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('Answer Org', 'active') RETURNING id`)
	teamID := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Answer Team', $2) RETURNING id`, orgID, now)
	userA := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ans-a', 'Ans A', 'ans-a@example.test', 'active') RETURNING id`)
	userB := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ans-b', 'Ans B', 'ans-b@example.test', 'active') RETURNING id`)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, userA, userB)

	machA := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ans-box-a', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userA, now)
	machB := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ans-box-b', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userB, now)
	humanA := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'ans-a', 'human', '', $3, $3) RETURNING id`, machA, userA, now)
	humanB := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'ans-b', 'human', '', $3, $3) RETURNING id`, machB, userB, now)
	author := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'ans-author', 'claude-code', 'alpha', $2, $2) RETURNING id`, machA, now)
	agentRecipient := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'ans-recipient', 'codex', 'alpha', $2, $2) RETURNING id`, machB, now)

	thread := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Answer thread', $1, 'team', $2, 'open', $3, $3) RETURNING id`, author, teamID, now)
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'member', $5), ($1, $3, 'member', $5), ($1, $4, 'member', $5)`, thread, humanA, humanB, author, now)

	question := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, content, options, created_at) VALUES ($1, $2, 'request', $3, 'Approve the change?', '["Yes","No"]'::jsonb, $4) RETURNING id`, thread, teamID, author, now)
	mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2), ($1, $3), ($1, $4)`, question, humanA, humanB, agentRecipient)

	mustExec(`INSERT INTO question_reminders (message_id, user_id, remind_at) VALUES ($1, $2, $3)`, question, userA, now.Add(24*time.Hour))

	uiRepo := postgres.NewUIRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)

	forYouQuestions := func(userID int64, at time.Time) map[int64]bool {
		t.Helper()
		data, err := uiRepo.GetForYouWithoutAlerts(ctx, userID, false, at)
		if err != nil {
			t.Fatalf("GetForYouWithoutAlerts(%d): %v", userID, err)
		}
		ids := make(map[int64]bool, len(data.PendingRequests))
		for _, item := range data.PendingRequests {
			ids[item.MessageID] = true
		}
		return ids
	}

	if !forYouQuestions(userB, now)[question] {
		t.Fatalf("before the answer, person B should see question %d in For You", question)
	}

	answerAt := now.Add(time.Hour)
	outcome, err := uiRepo.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:      question,
		ThreadID:       thread,
		ThreadTeamID:   &teamID,
		HumanAgentID:   humanB,
		UserID:         userB,
		OptionsJSON:    []byte(`[0]`),
		MessageContent: "Yes",
		ResultSummary:  "Yes",
		Now:            answerAt,
	})
	if err != nil {
		t.Fatalf("answer by B: %v", err)
	}
	if outcome.AlreadyResolved {
		t.Fatalf("answer by B reported already resolved on an open question")
	}

	if forYouQuestions(userA, answerAt)[question] {
		t.Fatalf("after B's answer, question %d is still in A's For You (A had postponed it)", question)
	}
	if forYouQuestions(userB, answerAt)[question] {
		t.Fatalf("after B's answer, question %d is still in B's For You", question)
	}

	counts, err := uiRepo.GetOverviewCounts(ctx, userA, answerAt.Add(-time.Hour))
	if err != nil {
		t.Fatalf("GetOverviewCounts(A): %v", err)
	}
	if counts.OpenRequests != 1 {
		t.Fatalf("OpenRequests for A = %d, want 1: only the agent recipient still waits", counts.OpenRequests)
	}
	pending, err := msgRepo.CountPendingRequests(ctx, thread)
	if err != nil {
		t.Fatalf("CountPendingRequests: %v", err)
	}
	if pending != 1 {
		t.Fatalf("CountPendingRequests = %d, want 1: the agent recipient still waits", pending)
	}
	recipients, err := msgRepo.ListPendingRequestRecipients(ctx, thread)
	if err != nil {
		t.Fatalf("ListPendingRequestRecipients: %v", err)
	}
	if len(recipients) != 1 || recipients[0].RequestID != question {
		t.Fatalf("pending recipients = %+v, want only the agent recipient of question %d", recipients, question)
	}
	openRequests, _, err := msgRepo.ListThreadRequests(ctx, thread, 0, "open", 10, 0, 0)
	if err != nil {
		t.Fatalf("ListThreadRequests(open): %v", err)
	}
	if len(openRequests) != 1 || openRequests[0].ID != question {
		t.Fatalf("open thread requests = %d, want question %d listed for the agent", len(openRequests), question)
	}

	var agentDone *time.Time
	if err := pool.QueryRow(ctx, `SELECT done_at FROM request_statuses WHERE message_id = $1 AND agent_id = $2`, question, agentRecipient).Scan(&agentDone); err != nil {
		t.Fatalf("read agent request status: %v", err)
	}
	if agentDone != nil {
		t.Fatalf("agent recipient row was closed by a person's answer, want it open")
	}

	outcome, err = uiRepo.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:      question,
		ThreadID:       thread,
		ThreadTeamID:   &teamID,
		HumanAgentID:   humanA,
		UserID:         userA,
		OptionsJSON:    []byte(`[1]`),
		MessageContent: "No",
		ResultSummary:  "No",
		Now:            answerAt.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("late answer by A: %v", err)
	}
	if !outcome.AlreadyResolved {
		t.Fatalf("late answer by A was accepted, want already resolved")
	}
}
