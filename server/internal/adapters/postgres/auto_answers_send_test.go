package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// TestAutomaticAnswerSending sends, holds and corrects automatic answers against
// the real schema, including the race with the person's own answer.
func TestAutomaticAnswerSending(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	seed := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := seed(`INSERT INTO users (login, display_name, email, created_at)
		VALUES ('autosender', 'Auto Sender', 'sender@example.test', $1) RETURNING id`, now)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	humanID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'person', 'demo', $2) RETURNING id`, machineID, userID)
	sessionID := seed(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'send1', 'claude-code', 'push', $2, $2) RETURNING id`, agentID, now)

	card := func() (int64, int64) {
		t.Helper()
		threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)
		seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'creator', $4) RETURNING id`, threadID, agentID, sessionID, now)
		id := seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, options, recommended, confidences, stakes, created_at)
			VALUES ($1, $2, 'request', $3, $4, 'Ship?', '["yes","no"]', 0, '[95,5]', 'none', $5) RETURNING id`, threadID, userID, agentID, sessionID, now)
		seed(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2) RETURNING id`, id, humanID)
		return id, threadID
	}

	ui := postgres.NewUIRepo(pool)
	worker := postgres.NewWorkerRepo(pool)
	decide := func(f domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool) {
		at, ok := domain.PlanAutoAnswerSend(f, time.Time{}, later)
		content := domain.AutomaticAnswerText("yes")
		return domain.AutoAnswerSend{Content: content, Result: content, PlannedAt: at, Now: later, EventData: []byte(`{"request_id":1}`)}, ok
	}
	send := func(id int64) bool {
		t.Helper()
		_, sent, err := worker.SendAutoAnswerTx(ctx, id, decide)
		if err != nil {
			t.Fatalf("send %d: %v", id, err)
		}
		return sent
	}
	candidates := func() map[int64]bool {
		t.Helper()
		ids, err := worker.ListAutoAnswerCandidates(ctx, later, 100)
		if err != nil {
			t.Fatalf("candidates: %v", err)
		}
		out := map[int64]bool{}
		for _, id := range ids {
			out[id] = true
		}
		return out
	}
	threshold := func(v apiv3.AutoAnswerThreshold, at time.Time) {
		t.Helper()
		if err := ui.SetAutoAnswerThreshold(ctx, userID, v, at); err != nil {
			t.Fatalf("threshold: %v", err)
		}
	}

	// Never set: nothing is even a candidate.
	first, _ := card()
	if candidates()[first] || send(first) {
		t.Fatal("no threshold: nothing may leave")
	}

	// A card older than the threshold change stays.
	threshold(apiv3.AutoAnswerThresholdFrom90, now.Add(time.Minute))
	if send(first) {
		t.Fatal("a card older than the change must stay")
	}
	threshold(apiv3.AutoAnswerThresholdNever, now.Add(-2*time.Hour))
	threshold(apiv3.AutoAnswerThresholdFrom90, now.Add(-time.Hour))

	held, _ := card()
	if status, ok, err := ui.HoldAutoAnswerTx(ctx, held, later); err != nil || !ok || status != apiv3.AutoAnswerStatusHeld {
		t.Fatalf("hold: %v %v %v", status, ok, err)
	}
	reminded, _ := card()
	if _, err := pool.Exec(ctx, `INSERT INTO question_reminders (message_id, user_id, remind_at, created_at) VALUES ($1, $2, $3, $3)`, reminded, userID, now); err != nil {
		t.Fatalf("reminder: %v", err)
	}
	withdrawn, _ := card()
	if _, err := pool.Exec(ctx, `UPDATE messages SET withdrawn_at = $2, withdrawn_reason = 'x', withdrawn_by = $3 WHERE id = $1`, withdrawn, now, humanID); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	closed, closedThread := card()
	// A voluntary close carries its conclusion, as the threads table requires.
	if _, err := pool.Exec(ctx, `UPDATE threads SET state = 'closed', closed_at = $2, closed_reason = 'voluntary', conclusion = 'closed by the test' WHERE id = $1`, closedThread, now); err != nil {
		t.Fatalf("close: %v", err)
	}
	for name, id := range map[string]int64{"held": held, "reminded": reminded, "withdrawn": withdrawn, "closed": closed} {
		if send(id) {
			t.Errorf("%s card was answered", name)
		}
	}

	lowered, _ := card()
	if !candidates()[lowered] {
		t.Fatal("the card must be a candidate")
	}
	threshold(apiv3.AutoAnswerThresholdNever, later)
	if send(lowered) {
		t.Fatal("a threshold turned off after the list must stop the send")
	}
	threshold(apiv3.AutoAnswerThresholdFrom90, now.Add(-time.Hour))

	sent, _ := card()
	if !send(sent) || send(sent) {
		t.Fatal("exactly one send expected")
	}
	if status, ok, err := ui.HoldAutoAnswerTx(ctx, sent, later); err != nil || !ok || status != apiv3.AutoAnswerStatusSent {
		t.Fatalf("hold after send: %v %v %v", status, ok, err)
	}
	rec, err := ui.GetAutoAnswerRecord(ctx, sent)
	if err != nil || rec.Status != apiv3.AutoAnswerStatusSent || rec.AnswerMessageID == 0 {
		t.Fatalf("record = %+v, %v", rec, err)
	}
	facts, err := ui.LoadAutoAnswerCorrectionFacts(ctx, sent, rec)
	if err != nil || facts.Received || facts.NobodyWillRead || facts.LaunchedSessions != 0 {
		t.Fatalf("facts = %+v, %v", facts, err)
	}
	// Launches are recorded under the connector's real spawn type; an
	// unrelated action of the requester must not count.
	for _, actionType := range []string{"odea/host.session.spawn", "odea/session.terminate"} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO actions (type, requester_kind, requester_session_id, requester_handle, depth, state, parameters, requested_at)
			VALUES ($1, 'agent', $2, 'author@demo', 1, 'done', jsonb_build_object('machine_id', $3::bigint), $4)
		`, actionType, sessionID, machineID, rec.SentAt); err != nil {
			t.Fatalf("seed action %s: %v", actionType, err)
		}
	}
	facts, err = ui.LoadAutoAnswerCorrectionFacts(ctx, sent, rec)
	if err != nil || facts.LaunchedSessions != 1 {
		t.Fatalf("launched sessions = %+v, %v; want 1 (spawn only)", facts, err)
	}

	// The memory decision source reads the card as automatic.
	decisionStatus := func() apiv3.AutoAnswerStatus {
		t.Helper()
		records, err := postgres.NewMemoryDecisionsRepo(pool, domain.SecretKeyRing{}).ListDecisionRecords(ctx, memoryports.DecisionFilter{ViewerUserID: userID, ViewerAgentID: agentID, Limit: 100})
		if err != nil {
			t.Fatalf("decisions: %v", err)
		}
		for _, rec := range records {
			if rec.Card != nil && rec.Card.MessageID == sent {
				return rec.Card.AutoAnswer
			}
		}
		t.Fatalf("card %d is missing from the decisions", sent)
		return ""
	}
	if got := decisionStatus(); got != apiv3.AutoAnswerStatusSent {
		t.Fatalf("decision source = %q", got)
	}
	row, err := ui.GetUIQuestionForAction(ctx, userID, sent)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	correct := uiports.CorrectAutoAnswerParams{
		RequestID: sent, ThreadID: row.ThreadID, ThreadOwnerUserID: row.ThreadOwnerUserID, HumanAgentID: humanID,
		MessageContent: "CORRECTION", ResultSummary: "Corrected", EventDataJSON: []byte(`{"request_id":1}`), Now: later,
	}
	if _, ok, err := ui.CorrectAutoAnswerTx(ctx, correct); err != nil || !ok {
		t.Fatalf("correct: %v %v", ok, err)
	}
	if _, ok, err := ui.CorrectAutoAnswerTx(ctx, correct); err != nil || ok {
		t.Fatalf("second correction: %v %v", ok, err)
	}
	var options string
	if err := pool.QueryRow(ctx, `SELECT answer_options::text FROM messages WHERE id = $1`, sent).Scan(&options); err != nil || options != "[0]" {
		t.Fatalf("first answer = %q, %v", options, err)
	}

	if got := decisionStatus(); got != apiv3.AutoAnswerStatusCorrected {
		t.Fatalf("decision source after correction = %q", got)
	}

	// The person and the worker answer together: exactly one answer.
	for range 10 {
		raced, threadID := card()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, _, err := worker.SendAutoAnswerTx(ctx, raced, decide); err != nil {
				t.Errorf("worker: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := ui.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
				RequestID: raced, ThreadID: threadID, ThreadOwnerUserID: &userID, HumanAgentID: humanID, UserID: userID,
				OptionsJSON: []byte(`[1]`), MessageContent: "no", ResultSummary: "no", Now: later,
			}); err != nil {
				t.Errorf("person: %v", err)
			}
		}()
		wg.Wait()
		if got := seed(`SELECT COUNT(*) FROM messages WHERE reply_to = $1`, raced); got != 1 {
			t.Fatalf("answers = %d", got)
		}
	}

	figures, err := ui.CountAutoAnswerFigures(ctx, userID, 90)
	if err != nil || figures.Option1 != 0 {
		t.Fatalf("figures count only the person's own answers: %+v, %v", figures, err)
	}
}
