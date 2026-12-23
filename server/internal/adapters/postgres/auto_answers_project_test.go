package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestAutomaticAnswerProjectThresholds checks, against the real schema, which
// threshold decides a card of a project: its own when it has one (above or below
// the global one, or never), the global one when it follows it, and the surviving
// project's when the card's project was merged into another.
func TestAutomaticAnswerProjectThresholds(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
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
		VALUES ('projowner', 'Project Owner', 'owner@example.test', $1) RETURNING id`, now)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	humanID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'person', 'demo', $2) RETURNING id`, machineID, userID)
	sessionID := seed(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'proj1', 'claude-code', 'push', $2, $2) RETURNING id`, agentID, now)
	project := func(name string) int64 {
		return seed(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, $2, $2) RETURNING id`, userID, name)
	}

	// The global threshold is from_80, set before every card.
	if err := postgres.NewUIRepo(pool).SetAutoAnswerThreshold(ctx, userID, apiv3.AutoAnswerThresholdFrom80, now.Add(-2*time.Hour)); err != nil {
		t.Fatalf("global threshold: %v", err)
	}
	projects := postgres.NewProjectsRepo(pool)
	ui := postgres.NewUIRepo(pool)

	// card posts a request at 90 % confidence for the given project (0 = none).
	card := func(projectID int64) int64 {
		t.Helper()
		threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)
		seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'creator', $4) RETURNING id`, threadID, agentID, sessionID, now)
		var pid any
		if projectID > 0 {
			pid = projectID
		}
		id := seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, options, recommended, confidences, stakes, created_at, project_id)
			VALUES ($1, $2, 'request', $3, $4, 'Ship?', '["yes","no"]', 0, '[90,10]', 'none', $5, $6) RETURNING id`, threadID, userID, agentID, sessionID, now, pid)
		seed(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2) RETURNING id`, id, humanID)
		return id
	}
	// answers reports whether the card's automatic answer would leave: the facts
	// as the worker reads them, through the same send rule.
	answers := func(id int64) bool {
		t.Helper()
		facts, err := ui.LoadAutoAnswerFacts(ctx, []int64{id})
		if err != nil {
			t.Fatalf("facts of %d: %v", id, err)
		}
		_, ok := domain.PlanAutoAnswerSend(facts[id], time.Time{}, later)
		return ok
	}

	above := project("above")   // own from_95, stricter than the global from_80
	below := project("below")   // own from_80 with the global at from_95 below
	follow := project("follow") // same as global
	mergedInto := project("surviving")
	merged := project("merged") // its own threshold is from_80; it was merged into "surviving"
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, above, apiv3.AutoAnswerThresholdFrom95, now.Add(-time.Hour)); err != nil {
		t.Fatalf("above: %v", err)
	}
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, mergedInto, apiv3.AutoAnswerThresholdFrom95, now.Add(-time.Hour)); err != nil {
		t.Fatalf("surviving: %v", err)
	}
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, merged, apiv3.AutoAnswerThresholdFrom80, now.Add(-time.Hour)); err != nil {
		t.Fatalf("merged: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE repositories SET merged_into_id = $2, merged_at = $3 WHERE id = $1`, merged, mergedInto, now); err != nil {
		t.Fatalf("merge: %v", err)
	}

	aboveCard := card(above)
	mergedCard := card(merged)
	noProject := card(0)
	followCard := card(follow)

	if answers(aboveCard) {
		t.Fatal("a project stricter than the global one must keep a 90 % card with the person")
	}
	if !answers(noProject) {
		t.Fatal("a card without project follows the global threshold")
	}
	if !answers(followCard) {
		t.Fatal("a project that follows the global threshold must answer like it")
	}
	if answers(mergedCard) {
		t.Fatal("a merged project uses the surviving project's threshold (from_95), not its own")
	}

	// A project looser than the global one answers below it.
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, below, apiv3.AutoAnswerThresholdFrom80, now.Add(-time.Hour)); err != nil {
		t.Fatalf("below: %v", err)
	}
	if err := ui.SetAutoAnswerThreshold(ctx, userID, apiv3.AutoAnswerThresholdFrom95, now.Add(-90*time.Minute)); err != nil {
		t.Fatalf("global from_95: %v", err)
	}
	belowCard := card(below)
	if !answers(belowCard) {
		t.Fatal("a project looser than the global one must answer a 90 % card")
	}

	// The facts of a merged card name the surviving project and its own threshold.
	facts, err := ui.LoadAutoAnswerFacts(ctx, []int64{mergedCard})
	if err != nil {
		t.Fatalf("facts: %v", err)
	}
	f := facts[mergedCard]
	if f.ProjectID == nil || *f.ProjectID != mergedInto {
		t.Fatalf("project of a merged card = %v, want the surviving project %d", f.ProjectID, mergedInto)
	}
	setting, scope := f.Governing()
	if scope != apiv3.AutoAnswerScopeProject || setting.Threshold != apiv3.AutoAnswerThresholdFrom95 {
		t.Fatalf("governing = (%q, %q), want the surviving project's from_95", setting.Threshold, scope)
	}
	if facts[noProject].ProjectID != nil {
		t.Fatal("a card without project has no project id")
	}
}

// Only the owner's write changes a project's threshold; a null threshold makes the
// project follow the global one, and the time of the change moves only when the
// value changes.
func TestProjectAutoAnswerThresholdWrites(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	var userID, repoID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email, created_at)
		VALUES ('writer', 'Writer', 'writer@example.test', $1) RETURNING id`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'writer/app', 'app') RETURNING id`, userID).Scan(&repoID); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	projects := postgres.NewProjectsRepo(pool)

	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID+1, repoID, apiv3.AutoAnswerThresholdFrom90, now); err != nil {
		t.Fatalf("write by another person: %v", err)
	}
	if got, _ := projects.GetProjectAutoAnswerSetting(ctx, repoID); got.Threshold != "" {
		t.Fatalf("another person changed the threshold to %q", got.Threshold)
	}

	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, repoID, apiv3.AutoAnswerThresholdFrom90, now); err != nil {
		t.Fatalf("set: %v", err)
	}
	first, _ := projects.GetProjectAutoAnswerSetting(ctx, repoID)
	if first.Threshold != apiv3.AutoAnswerThresholdFrom90 || !first.SetAt.Equal(now) {
		t.Fatalf("after set: %+v", first)
	}
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, repoID, apiv3.AutoAnswerThresholdFrom90, now.Add(time.Hour)); err != nil {
		t.Fatalf("same value: %v", err)
	}
	if again, _ := projects.GetProjectAutoAnswerSetting(ctx, repoID); !again.SetAt.Equal(now) {
		t.Fatalf("same value moved the change time to %v", again.SetAt)
	}
	if err := projects.SetProjectAutoAnswerThreshold(ctx, userID, repoID, "", now.Add(2*time.Hour)); err != nil {
		t.Fatalf("follow global: %v", err)
	}
	if back, _ := projects.GetProjectAutoAnswerSetting(ctx, repoID); back.Threshold != "" || !back.SetAt.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("follow global: %+v", back)
	}
	global, err := projects.GetGlobalAutoAnswerSetting(ctx, userID)
	if err != nil || global.Threshold != apiv3.AutoAnswerThresholdNever {
		t.Fatalf("global of a new user: %+v %v", global, err)
	}
	figures, err := projects.CountProjectAutoAnswerFigures(ctx, userID, repoID, 90)
	if err != nil || figures.Option1 != 0 || figures.OtherOption != 0 || figures.TextOnly != 0 {
		t.Fatalf("figures of an empty project: %+v %v", figures, err)
	}
}

// TestCorrectionSettingsAfterASentAnswer checks the correction of an automatic
// answer that already left: the card no longer waits, so the open facts lose the
// person, but the person's global threshold and the card's project (the one that
// governed the answer) are still read for the correction.
func TestCorrectionSettingsAfterASentAnswer(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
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
		VALUES ('corrector', 'Corrector', 'corrector@example.test', $1) RETURNING id`, now)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	humanID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'person', 'demo', $2) RETURNING id`, machineID, userID)
	sessionID := seed(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'corr1', 'claude-code', 'push', $2, $2) RETURNING id`, agentID, now)
	projectID := seed(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, auto_answer_threshold, auto_answer_threshold_set_at)
		VALUES ($1, 'corr/app', 'app', 'from_80', $2) RETURNING id`, userID, now.Add(-time.Hour))

	ui := postgres.NewUIRepo(pool)
	worker := postgres.NewWorkerRepo(pool)
	if err := ui.SetAutoAnswerThreshold(ctx, userID, apiv3.AutoAnswerThresholdFrom95, now.Add(-90*time.Minute)); err != nil {
		t.Fatalf("global from_95: %v", err)
	}
	// A 90 % card in the project (from_80) is answered by the project's threshold,
	// although the global one (from_95) would have kept it.
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Corrections', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4) RETURNING id`, threadID, agentID, sessionID, now)
	card := seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, options, recommended, confidences, stakes, created_at, project_id)
		VALUES ($1, $2, 'request', $3, $4, 'Ship?', '["yes","no"]', 0, '[90,10]', 'none', $5, $6) RETURNING id`, threadID, userID, agentID, sessionID, now, projectID)
	seed(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2) RETURNING id`, card, humanID)

	decide := func(f domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool) {
		at, ok := domain.PlanAutoAnswerSend(f, time.Time{}, later)
		content := domain.AutomaticAnswerText("yes")
		return domain.AutoAnswerSend{Content: content, Result: content, PlannedAt: at, Now: later, EventData: []byte(`{"request_id":1}`)}, ok
	}
	_, sent, err := worker.SendAutoAnswerTx(ctx, card, decide)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !sent {
		t.Fatal("the project's from_80 threshold must answer a 90 % card")
	}

	// The card no longer waits: the open facts do not see the person any more.
	open, err := ui.LoadAutoAnswerFacts(ctx, []int64{card})
	if err != nil {
		t.Fatalf("open facts: %v", err)
	}
	if open[card].AskedUserID != 0 {
		t.Fatalf("a sent card should have no open wait, got asked user %d", open[card].AskedUserID)
	}

	// The correction still reads the person's settings and the project that governed the answer.
	settings, err := ui.LoadAutoAnswerSettings(ctx, card, userID)
	if err != nil {
		t.Fatalf("correction settings: %v", err)
	}
	if settings.ProjectID == nil || *settings.ProjectID != projectID {
		t.Fatalf("project of a sent card = %v, want %d", settings.ProjectID, projectID)
	}
	governing, scope := settings.Governing()
	if scope != apiv3.AutoAnswerScopeProject || governing.Threshold != apiv3.AutoAnswerThresholdFrom80 {
		t.Fatalf("governing after the send = (%q, %q), want the project's from_80", governing.Threshold, scope)
	}
	if settings.Global.Threshold != apiv3.AutoAnswerThresholdFrom95 {
		t.Fatalf("global = %q, want from_95", settings.Global.Threshold)
	}
}
