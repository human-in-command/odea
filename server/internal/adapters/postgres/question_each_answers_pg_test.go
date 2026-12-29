package postgres_test

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestEachPersonQuestionWaitsForEveryone(t *testing.T) {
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

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('Each Org', 'active') RETURNING id`)
	teamID := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Each Team', $2) RETURNING id`, orgID, now)
	machine := int64(0)
	person := func(login, name string) (int64, int64) {
		userID := one(`INSERT INTO users (login, display_name, email, state, auto_answer_threshold) VALUES ($1, $2, $1 || '@example.test', 'active', 'from_80') RETURNING id`, login, name)
		mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, userID)
		machine = one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ($1 || '-box', $2, 'machine', FALSE, FALSE, $3) RETURNING id`, login, userID, now)
		return userID, one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, $3, 'human', '', $4, $4) RETURNING id`, machine, userID, login, now)
	}
	userA, humanA := person("each-a", "Each A")
	userB, humanB := person("each-b", "Each B")
	userC, humanC := person("each-c", "Each C")
	author := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'each-author', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, now)

	thread := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Each thread', $1, 'team', $2, 'open', $3, $3) RETURNING id`, author, teamID, now)
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'member', $6), ($1, $3, 'member', $6), ($1, $4, 'member', $6), ($1, $5, 'member', $6)`, thread, humanA, humanB, humanC, author, now)

	ask := func(mode string, recipients ...int64) int64 {
		id := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, content, options, confidences, stakes, answer_mode, created_at) VALUES ($1, $2, 'request', $3, 'Do you both agree?', '["Yes","No"]'::jsonb, '[90,10]'::jsonb, 'none', $4, $5) RETURNING id`, thread, teamID, author, mode, now)
		for _, recipient := range recipients {
			mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, id, recipient)
		}
		return id
	}
	question := ask("each", humanA, humanB)
	withdrawn := ask("each", humanA, humanB)
	single := ask("any", humanA)
	alone := ask("each", humanA)
	for _, userID := range []int64{userA, userB} {
		mustExec(`INSERT INTO question_reminders (message_id, user_id, remind_at) VALUES ($1, $2, $3)`, question, userID, now.Add(-time.Minute))
	}

	uiRepo := postgres.NewUIRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)

	candidates, err := postgres.NewWorkerRepo(pool).ListAutoAnswerCandidates(ctx, now.Add(time.Hour), 10)
	if err != nil {
		t.Fatalf("ListAutoAnswerCandidates: %v", err)
	}
	if !slices.Equal(candidates, []int64{single}) {
		t.Fatalf("auto answer candidates = %v, want only %d: an each-person question (%d) is never one", candidates, single, alone)
	}

	forYou := func(userID int64) map[int64]uiports.UIPendingRequest {
		t.Helper()
		data, err := uiRepo.GetForYouWithoutAlerts(ctx, userID, false, now.Add(2*time.Hour))
		if err != nil {
			t.Fatalf("GetForYouWithoutAlerts(%d): %v", userID, err)
		}
		items := make(map[int64]uiports.UIPendingRequest, len(data.PendingRequests))
		for _, item := range data.PendingRequests {
			items[item.MessageID] = item
		}
		return items
	}
	answer := func(requestID, agentID, userID int64, text string, at time.Time) uiports.AnswerUIQuestionOutcome {
		t.Helper()
		outcome, err := uiRepo.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
			RequestID: requestID, ThreadID: thread, ThreadTeamID: &teamID, HumanAgentID: agentID, UserID: userID,
			AnswerText: &text, MessageContent: text, ResultSummary: text, Now: at,
		})
		if err != nil {
			t.Fatalf("answer %d by %d: %v", requestID, userID, err)
		}
		return outcome
	}

	if got := answer(question, humanC, userC, "me too", now); !got.NotRecipient {
		t.Fatalf("a person not addressed answered: %+v", got)
	}

	first := answer(question, humanA, userA, "yes from A", now.Add(time.Hour))
	if first.Settled || first.AnswerState == nil || first.AnswerState.AnsweredCount != 1 || first.AnswerState.ExpectedCount != 2 ||
		len(first.AnswerState.Missing) != 1 {
		t.Fatalf("first answer = %+v %+v", first, first.AnswerState)
	}
	forYouA, forYouB := forYou(userA), forYou(userB)
	if _, inA := forYouA[question]; inA {
		t.Fatalf("after A's answer the question must leave A's For You")
	}
	bQuestion, inB := forYouB[question]
	if !inB || bQuestion.AnswerMode != apiv3.QuestionAnswerModeEach || bQuestion.AnswerState == nil ||
		bQuestion.AnswerState.Mode != apiv3.QuestionAnswerModeEach || bQuestion.AnswerState.Settled ||
		bQuestion.AnswerState.AnsweredCount != 1 || bQuestion.AnswerState.ExpectedCount != 2 ||
		len(bQuestion.AnswerState.Answers) != 1 || bQuestion.AnswerState.Answers[0].Name != "Each A" ||
		bQuestion.AnswerState.Answers[0].Text != "yes from A" ||
		len(bQuestion.AnswerState.Missing) != 1 || bQuestion.AnswerState.Missing[0].Name != "Each B" {
		t.Fatalf("B's For You entry for question = %+v %+v", bQuestion, bQuestion.AnswerState)
	}
	aSingle, inASingle := forYouA[single]
	if !inASingle || aSingle.AnswerMode != apiv3.QuestionAnswerModeAny || aSingle.AnswerState == nil ||
		aSingle.AnswerState.Mode != apiv3.QuestionAnswerModeAny || aSingle.AnswerState.ExpectedCount != 1 {
		t.Fatalf("A's For You entry for single = %+v %+v", aSingle, aSingle.AnswerState)
	}
	var reminders int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM question_reminders WHERE message_id = $1`, question).Scan(&reminders); err != nil || reminders != 1 {
		t.Fatalf("reminders = %d %v, want only B's", reminders, err)
	}
	if got := answer(question, humanA, userA, "again", now.Add(time.Hour)); !got.AlreadyResolved {
		t.Fatalf("A answered twice: %+v", got)
	}

	keys, err := uiRepo.ListForYouHistoryKeys(ctx, userA, math.MaxInt64, false, 10)
	if err != nil || len(keys) == 0 {
		t.Fatalf("history keys = %v %v", keys, err)
	}
	rows, err := uiRepo.ListForYouHistoryRows(ctx, userA, []int64{question}, now.Add(2*time.Hour))
	if err != nil || len(rows) != 1 {
		t.Fatalf("history rows = %d %v", len(rows), err)
	}
	row := rows[0]
	if row.Waiting || row.AnswerText != "yes from A" || row.AnsweredByName != "Each A" || row.AnsweredAt == nil ||
		row.AnswerState == nil || len(row.AnswerState.Answers) != 1 || row.AnswerState.Answers[0].Name != "Each A" {
		t.Fatalf("history row = %+v %+v", row, row.AnswerState)
	}

	answer(withdrawn, humanA, userA, "yes", now.Add(time.Hour))
	if _, err := msgRepo.WithdrawRequest(ctx, withdrawn, author, "no longer needed", now.Add(time.Hour)); err != nil {
		t.Fatalf("withdraw before the last answer: %v", err)
	}
	if _, ok := forYou(userB)[withdrawn]; ok {
		t.Fatalf("withdrawn question %d still in B's For You", withdrawn)
	}
	withdrawnRows, err := uiRepo.ListForYouHistoryRows(ctx, userB, []int64{withdrawn}, now.Add(2*time.Hour))
	if err != nil || len(withdrawnRows) != 1 || withdrawnRows[0].WithdrawnAt == nil || withdrawnRows[0].WithdrawnBy != string(apiv3.QuestionCloserAuthor) {
		t.Fatalf("author-withdrawn history row for B = %+v %v", withdrawnRows, err)
	}

	closeTime := now.Add(80 * time.Minute)
	closeFor := func(requestID, agentID int64) uiports.CloseUIQuestionOutcome {
		t.Helper()
		outcome, err := uiRepo.CloseUIQuestionTx(ctx, uiports.CloseUIQuestionTxParams{
			RequestID: requestID, ThreadID: thread, ThreadTeamID: &teamID, HumanAgentID: agentID, Reason: "not for me",
			SystemContent: "closed without answering.", EventDataJSON: []byte(`{}`), Now: closeTime,
		})
		if err != nil {
			t.Fatalf("close %d by %d: %v", requestID, agentID, err)
		}
		return outcome
	}
	passed := ask("each", humanA, humanB)
	for _, userID := range []int64{userA, userB} {
		mustExec(`INSERT INTO question_reminders (message_id, user_id, remind_at) VALUES ($1, $2, $3)`, passed, userID, now.Add(-time.Minute))
	}
	if got := closeFor(passed, humanC); !got.NotRecipient {
		t.Fatalf("a person not addressed closed: %+v", got)
	}
	if got := closeFor(passed, humanA); got.Settled || got.Withdrawn || got.AnswerState == nil || got.AnswerState.ExpectedCount != 1 {
		t.Fatalf("first close = %+v %+v", got, got.AnswerState)
	}
	closedRows, err := uiRepo.ListForYouHistoryRows(ctx, userA, []int64{passed}, now.Add(2*time.Hour))
	if err != nil || len(closedRows) != 1 || closedRows[0].Waiting || closedRows[0].AnsweredAt != nil ||
		closedRows[0].WithdrawnAt == nil || !closedRows[0].WithdrawnAt.Equal(closeTime) ||
		closedRows[0].WithdrawnBy != string(apiv3.QuestionCloserReader) {
		t.Fatalf("history row after A closed own share = %+v %v", closedRows, err)
	}
	_, inAPassed := forYou(userA)[passed]
	_, inBPassed := forYou(userB)[passed]
	if inAPassed || !inBPassed {
		t.Fatalf("A's close must take the question out of A's For You only")
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM question_reminders WHERE message_id = $1`, passed).Scan(&reminders); err != nil || reminders != 1 {
		t.Fatalf("reminders after A's close = %d %v, want only B's", reminders, err)
	}
	if got := closeFor(passed, humanB); !got.Settled || !got.Withdrawn {
		t.Fatalf("last close with no answer = %+v, want withdrawn", got)
	}
	answeredThenClosed := ask("each", humanA, humanB)
	answer(answeredThenClosed, humanA, userA, "yes", now.Add(time.Hour))
	if got := closeFor(answeredThenClosed, humanB); !got.Settled || got.Withdrawn {
		t.Fatalf("close after an answer = %+v, want settled with the answer", got)
	}
	bClosedRows, err := uiRepo.ListForYouHistoryRows(ctx, userB, []int64{answeredThenClosed}, now.Add(2*time.Hour))
	if err != nil || len(bClosedRows) != 1 || bClosedRows[0].Waiting || bClosedRows[0].AnsweredAt != nil ||
		bClosedRows[0].WithdrawnAt == nil || !bClosedRows[0].WithdrawnAt.Equal(closeTime) ||
		bClosedRows[0].WithdrawnBy != string(apiv3.QuestionCloserReader) {
		t.Fatalf("history row after B closed settled question = %+v %v", bClosedRows, err)
	}

	anyBoth := ask("any", humanA, humanB)
	mustExec(`INSERT INTO question_reminders (message_id, user_id, remind_at) VALUES ($1, $2, $3)`, anyBoth, userB, now.Add(-time.Minute))
	unblocked, err := msgRepo.UnblockQuestionsOnParticipantLeave(ctx, thread, humanB, nil, now.Add(90*time.Minute))
	if err != nil {
		t.Fatalf("B leaves: %v", err)
	}
	if len(unblocked) != 1 || unblocked[0].RequestID != question || unblocked[0].Mode != apiv3.QuestionAnswerModeEach ||
		!unblocked[0].Settled || unblocked[0].ExpectedCount != 1 {
		t.Fatalf("unblocked = %+v, want only each question %d settled with 1/1", unblocked, question)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM question_reminders WHERE user_id = $1 AND message_id = ANY($2::bigint[])`, userB, []int64{question, anyBoth}).Scan(&reminders); err != nil || reminders != 0 {
		t.Fatalf("reminders for leaving B with nil userID = %d %v, want 0", reminders, err)
	}
	_, inBAny := forYou(userB)[anyBoth]
	_, inAAny := forYou(userA)[anyBoth]
	if inBAny || !inAAny {
		t.Fatalf("any question %d must leave B's For You and remain open for A", anyBoth)
	}
	var answeredBy *int64
	if err := pool.QueryRow(ctx, `SELECT answered_by FROM messages WHERE id = $1 AND answered_at IS NOT NULL`, question).Scan(&answeredBy); err != nil ||
		answeredBy == nil || *answeredBy != humanA {
		t.Fatalf("settled question answered_by = %v %v, want %d", answeredBy, err, humanA)
	}
	states, err := msgRepo.ListQuestionAnswerStates(ctx, []int64{question}, false)
	if err != nil {
		t.Fatalf("ListQuestionAnswerStates: %v", err)
	}
	if s := states[question]; s == nil || !s.Settled || len(s.Answers) != 1 || len(s.Left) != 1 || len(s.Missing) != 0 {
		t.Fatalf("state after B left = %+v", states[question])
	}

	batched := ask("each", humanA, humanC)
	answer(batched, humanA, userA, "yes for C", now.Add(time.Hour))
	fyCtx, fyCounter := dbtrace.WithCounter(ctx)
	fyData, err := uiRepo.GetForYouWithoutAlerts(fyCtx, userC, false, now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("GetForYouWithoutAlerts(userC): %v", err)
	}
	if fyCounter.Count() != 1 {
		t.Fatalf("GetForYouWithoutAlerts issued %d queries, want 1", fyCounter.Count())
	}
	if len(fyData.PendingRequests) != 1 || fyData.PendingRequests[0].MessageID != batched {
		t.Fatalf("userC pending requests = %+v, want only %d", fyData.PendingRequests, batched)
	}
	got := fyData.PendingRequests[0]
	if got.AnswerMode != apiv3.QuestionAnswerModeEach || got.AnswerState == nil ||
		got.AnswerState.Mode != apiv3.QuestionAnswerModeEach || got.AnswerState.Settled ||
		got.AnswerState.AnsweredCount != 1 || got.AnswerState.ExpectedCount != 2 ||
		len(got.AnswerState.Answers) != 1 || got.AnswerState.Answers[0].Name != "Each A" ||
		got.AnswerState.Answers[0].Text != "yes for C" ||
		len(got.AnswerState.Missing) != 1 || got.AnswerState.Missing[0].Name != "Each C" {
		t.Fatalf("batched For You answer state = %+v %+v", got, got.AnswerState)
	}
}
