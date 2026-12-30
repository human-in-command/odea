package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestForYouMergedReadsStayOneStatementEach(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	owner := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ceil-owner', 'Ceil Owner', 'ceil-owner@example.test', 'active') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ceil-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	agent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'ceil-agent', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, now)
	previous := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, role, started_at, last_seen_at) VALUES ($1, 'ceil1', 'claude', 'push', 'first role', $2, $2) RETURNING id`, agent, now)
	successor := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'ceil2', 'claude', 'push', $2, $2) RETURNING id`, agent, now)
	exec(`INSERT INTO handoffs (session_id, agent_id, successor_session_id, state, requester_kind, requester_handle, owner_user_id, requested_at, done_at, trigger_kind, handoff_note)
		VALUES ($1, $2, $3, 'done', 'operator', 'ceil-owner@odea', $4, $5, $5, 'auto', 'note')`, previous, agent, successor, owner, now.Add(-24*time.Hour))

	installation := one(`INSERT INTO installations (machine_id, tool, capabilities, launch_consent_kind, launch_consent_state, measured_at)
		VALUES ($1, 'claude-code', '{"models":[{"id":"m1","context_window":1000}]}'::jsonb, 'unprompted_actions', 'required', $2) RETURNING id`, machine, now)
	exec(`INSERT INTO actions (type, target_installation_id, requester_kind, requester_handle, depth, state, result, requested_at, finished_at)
		VALUES ($1, $2, 'operator', 'ceil-owner@odea', 1, 'done', '{"ok":true}'::jsonb, $3, $3)`, apiv3.ActionLaunchConsentGive, installation, now)
	exec(`INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by) VALUES ($1, 'tool', 'claude-code', 'confirmed', $2, 'ceil-owner@odea')`, machine, now)
	exec(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, 'operator', 'ceil-owner@odea', 1, 'requested', '{"since":"2026-12-30T11:00:00Z","tool":"bash","description":"run"}'::jsonb, $3)`, domain.ActionTypePermissionWait, successor, now)
	exec(`INSERT INTO session_metrics (session_id, context_used, context_max, measured_at) VALUES ($1, 420, 1000, $2)`, successor, now)
	exec(`INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at) VALUES ($1, 'alpha', 3, '#112233', 'ceil-owner@odea', $2)`, owner, now)

	repo := postgres.NewUIRepo(pool)

	mainCtx, mainCounter := dbtrace.WithCounter(ctx)
	data, err := repo.GetForYouWithoutAlerts(mainCtx, owner, false, now)
	if err != nil {
		t.Fatalf("GetForYouWithoutAlerts: %v", err)
	}
	if mainCounter.Count() > 2 {
		t.Fatalf("main read and newcomer guide issued %d statements, ceiling 2", mainCounter.Count())
	}
	if len(data.UnseenHandoffs) != 1 || data.UnseenHandoffs[0].Meta == nil {
		t.Fatalf("unseen handoffs = %+v", data.UnseenHandoffs)
	}
	if meta := data.UnseenHandoffs[0].Meta; meta.Requester != "ceil-owner@odea" || meta.PrevName != "first role" || meta.SuccCode != "ceil2" || meta.SuccName != "ceil2" {
		t.Fatalf("handoff meta = %+v", meta)
	}

	sectionCtx, sectionCounter := dbtrace.WithCounter(ctx)
	sections, err := repo.ListForYouSections(sectionCtx, owner, now.Add(-48*time.Hour), now)
	if err != nil {
		t.Fatalf("ListForYouSections: %v", err)
	}
	if sectionCounter.Count() != 1 {
		t.Fatalf("sections issued %d statements, ceiling 1", sectionCounter.Count())
	}
	extras := sections.Extras
	if extras == nil || extras.WaitCardsErr != nil || extras.ConsentErr != nil {
		t.Fatalf("extras = %+v", extras)
	}

	waits, err := repo.ListOpenPermissionWaitCards(ctx, owner)
	if err != nil || len(waits) != 1 || len(extras.WaitCards) != 1 {
		t.Fatalf("wait cards = %+v, alone = %+v (%v)", extras.WaitCards, waits, err)
	}
	got, want := extras.WaitCards[0], waits[0]
	if !got.RequestedAt.Equal(want.RequestedAt) {
		t.Fatalf("wait card time = %v, want %v", got.RequestedAt, want.RequestedAt)
	}
	got.RequestedAt = want.RequestedAt
	if got != want {
		t.Fatalf("wait card = %+v, want %+v", got, want)
	}

	installations, err := repo.ListConsentAwaitingInstallations(ctx, owner)
	if err != nil || len(installations) != 1 || len(extras.Consent.Installations) != 1 {
		t.Fatalf("consent installations = %+v, alone = %+v (%v)", extras.Consent.Installations, installations, err)
	}
	merged, alone := extras.Consent.Installations[0].Installation, installations[0].Installation
	if merged.ID != alone.ID || merged.MachineID != alone.MachineID || merged.MachineName != alone.MachineName || merged.Tool != alone.Tool ||
		!reflect.DeepEqual(merged.LaunchConsent, alone.LaunchConsent) || extras.Consent.Installations[0].LastActivityAt == nil {
		t.Fatalf("consent installation = %+v, want %+v", merged, alone)
	}
	actions, err := repo.ListLastConsentActions(ctx, []int64{installation})
	if err != nil || len(actions) != 1 || len(extras.Consent.Actions) != 1 {
		t.Fatalf("consent actions = %+v, alone = %+v (%v)", extras.Consent.Actions, actions, err)
	}
	if a, b := extras.Consent.Actions[0], actions[0]; a.ActionID != b.ActionID || a.State != b.State || string(a.Result) != string(b.Result) {
		t.Fatalf("consent action = %+v, want %+v", a, b)
	}
	choices, err := repo.ListLaunchInventoryChoices(ctx, owner)
	if err != nil || !reflect.DeepEqual(extras.Consent.Choices, choices) {
		t.Fatalf("choices = %+v, want %+v (%v)", extras.Consent.Choices, choices, err)
	}
	colors, err := repo.ListRepoColorSlots(ctx, owner)
	if err != nil || !reflect.DeepEqual(extras.RepoColors, colors) {
		t.Fatalf("repo colors = %+v, want %+v (%v)", extras.RepoColors, colors, err)
	}

	cardCtx, cardCounter := dbtrace.WithCounter(ctx)
	cards, err := repo.ListForYouSessionCards(cardCtx, owner)
	if err != nil {
		t.Fatalf("ListForYouSessionCards: %v", err)
	}
	if cardCounter.Count() != 1 {
		t.Fatalf("session cards issued %d statements, ceiling 1", cardCounter.Count())
	}
	declared, err := postgres.NewSessionRepo(pool).ListInstallationsDeclaredModels(ctx, []int64{machine})
	if err != nil || !cards.DeclaredModelsRead || len(declared) != 1 || len(cards.DeclaredModels) != 1 {
		t.Fatalf("declared models = %+v, alone = %+v (%v)", cards.DeclaredModels, declared, err)
	}
	if m := cards.DeclaredModels[0]; m.MachineID != declared[0].MachineID || m.Tool != declared[0].Tool || string(m.ModelsRaw) != string(declared[0].ModelsRaw) {
		t.Fatalf("declared model = %+v, want %+v", m, declared[0])
	}
}
