package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestIncidentSessionIDMigration000151(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000151_")); err != nil {
		t.Fatalf("migrate pre-000151: %v", err)
	}
	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	user := seedID(`INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	newMachine := func(name string) (machine, agent int64) {
		machine = seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ($1, $2, 'machine', FALSE, FALSE, $3) RETURNING id`, name, user, now)
		agent = seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'dev', 'claude-code', 'repo', $2, $2) RETURNING id`, machine, now)
		return machine, agent
	}
	laptop, agent := newMachine("laptop")
	_, otherAgent := newMachine("tower")
	if _, err := pool.Exec(ctx, `ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_code_key`); err != nil {
		t.Fatalf("let sessions share a code: %v", err)
	}
	newSession := func(agentID int64, code, key string) int64 {
		return seedID(`INSERT INTO sessions (agent_id, code, session_key, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, $3, 'claude-code', 'push', $4, $4) RETURNING id`, agentID, code, key, now)
	}
	first := newSession(agent, "nalvo", "key-first")
	second := newSession(agent, "nalvo", "key-second")
	alone := newSession(agent, "pruve", "key-alone")
	foreign := newSession(otherAgent, "zorai", "key-foreign")

	legacy := func(message, code string, details any) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO connector_incidents (kind, severity, machine, owner_user_id, session_code, message, details)
			VALUES ('wake_failure', 'warning', 'laptop', $1, $2, $3, COALESCE($4::jsonb, '{}'::jsonb))`, user, code, message, details); err != nil {
			t.Fatalf("seed incident %s: %v", message, err)
		}
	}
	legacy("by details", "key-second", map[string]int64{"session_id": second})
	legacy("by code", "pruve", nil)
	legacy("shared code", "nalvo", nil)
	legacy("other machine", "", map[string]int64{"session_id": foreign})

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000151: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000151_incident_session_id.sql")
	if err != nil {
		t.Fatalf("read 000151: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000151: %v", err)
	}

	repo := postgres.NewIncidentRepo(pool)
	all, err := repo.ListIncidents(ctx, domain.IncidentFilter{})
	if err != nil {
		t.Fatalf("list incidents: %v", err)
	}
	filled := map[string]int64{}
	for _, inc := range all {
		if inc.SessionID != nil {
			filled[inc.Message] = *inc.SessionID
		}
	}
	if len(filled) != 2 || filled["by details"] != second || filled["by code"] != alone {
		t.Fatalf("filled = %v, want by details=%d and by code=%d only", filled, second, alone)
	}

	for _, tc := range []struct {
		name      string
		number    int64
		reference string
		want      int64
	}{
		{"number", first, "", first},
		{"number of another machine", foreign, "", 0},
		{"key", 0, "key-second", second},
		{"code", 0, "pruve", alone},
		{"shared code", 0, "nalvo", 0},
	} {
		found, err := repo.FindReportedSession(ctx, laptop, tc.number, tc.reference)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got int64
		if found != nil {
			got = found.ID
		}
		if got != tc.want {
			t.Errorf("%s: session %d, want %d", tc.name, got, tc.want)
		}
	}

	for _, id := range []int64{first, second} {
		suspended := domain.ConnectorIncident{Kind: domain.IncidentKindAutoHandoffSuspended, Severity: domain.IncidentSeverityError,
			SessionID: &id, SessionCode: "nalvo", Message: "suspended", OccurredAt: now, CreatedAt: now}
		for round, want := range []bool{true, false} {
			if _, inserted, err := repo.InsertIncidentIfAbsentForSession(ctx, suspended); err != nil || inserted != want {
				t.Fatalf("session %d round %d: inserted=%v err=%v", id, round, inserted, err)
			}
		}
	}
	counts, err := repo.CountRecentSessionIncidents(ctx, time.Time{}, []string{domain.IncidentKindAutoHandoffSuspended})
	if err != nil || len(counts) != 2 || counts[0].Count != 1 || counts[1].Count != 1 {
		t.Fatalf("counts = %+v (%v), want one per session", counts, err)
	}
}
