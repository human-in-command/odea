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

func TestMessageSilentMigration000113(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000113_")); err != nil {
		t.Fatalf("migrate pre-000113: %v", err)
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('owner-silent-mig', 'Owner', 'owner-silent-mig@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'host-silent-mig', 'machine', $2)
		RETURNING id
	`, userID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'agent-silent-mig', 'example/repo', $2, $2)
		RETURNING id
	`, machineID, now).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (owner_user_id, subject, created_by, scope, state, created_at)
		VALUES ($1, 'Silent migration thread', $2, 'personal', 'open', $3)
		RETURNING id
	`, userID, agentID, now).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}

	type seedCase struct {
		name         string
		kind         string
		event        string
		data         string // empty string seeds NULL event_data
		contentKeyID string // empty string seeds NULL content_key_id
		wantSilent   bool
	}
	cases := []seedCase{
		{"waiting_turn null data", domain.MessageKindSystem, "waiting_turn", "", "", true},
		{"waiting_turn encrypted", domain.MessageKindSystem, "waiting_turn", `"sealed-payload"`, "k1", true},
		{"invited encrypted sealed string", domain.MessageKindSystem, "invited", `"sealed-payload"`, "k1", false},
		{"renamed encrypted object not guessed", domain.MessageKindSystem, "renamed", `{"session":"s1"}`, "k1", false},
		{"renamed null session key", domain.MessageKindSystem, "renamed", `{"session":null}`, "", false},
		{"document null files key", domain.MessageKindSystem, "document", `{"files":null}`, "", false},
		{"invited null keys", domain.MessageKindSystem, "invited", `{"successor":null,"credit":null}`, "", false},
		{"renamed non-object json array", domain.MessageKindSystem, "renamed", `["session"]`, "", false},
		{"renamed session", domain.MessageKindSystem, "renamed", `{"session":"s1"}`, "", true},
		{"renamed subject", domain.MessageKindSystem, "renamed", `{"old":"A","new":"B"}`, "", false},
		{"document ready", domain.MessageKindSystem, "document", `{"action":"ready","title":"Spec"}`, "", true},
		{"document zero files", domain.MessageKindSystem, "document", `{"files":0}`, "", true},
		{"document plain", domain.MessageKindSystem, "document", `{"title":"Spec"}`, "", false},
		{"block_status", domain.MessageKindSystem, "block_status", `{"block":1}`, "", true},
		{"block_remark", domain.MessageKindSystem, "block_remark", `{"bloc":1}`, "", true},
		{"document_remark", domain.MessageKindSystem, "document_remark", `{"document":9}`, "", true},
		{"effort session", domain.MessageKindSystem, "effort", `{"session":"s1"}`, "", true},
		{"end_warned session", domain.MessageKindSystem, "end_warned", `{"session":"s1"}`, "", true},
		{"goal confirmed bool", domain.MessageKindSystem, "goal", `{"confirmed":true}`, "", true},
		{"goal reconfirme bool", domain.MessageKindSystem, "goal", `{"reconfirme":true}`, "", true},
		{"goal confirmed string", domain.MessageKindSystem, "goal", `{"confirmed":"true"}`, "", false},
		{"goal updated", domain.MessageKindSystem, "goal", `{"goal":"Ship"}`, "", false},
		{"invited by credit_moved", domain.MessageKindSystem, "invited", `{"by":"credit_moved"}`, "", true},
		{"invited cause credit_moved", domain.MessageKindSystem, "invited", `{"cause":"credit_moved"}`, "", true},
		{"invited typed requested", domain.MessageKindSystem, "invited", `{"cause":"requested","invitee":"peer@host"}`, "", false},
		{"invited legacy bare", domain.MessageKindSystem, "invited", `{"invite":"peer@host"}`, "", false},
		{"closed", domain.MessageKindSystem, "closed", `{"conclusion":"Done"}`, "", false},
		{"non-system message", domain.MessageKindMessage, "answer_corrected", `{}`, "", false},
	}

	ids := make([]int64, len(cases))
	for i, tc := range cases {
		var authorParam, dataParam, keyParam any
		if tc.kind != domain.MessageKindSystem {
			authorParam = agentID
		}
		if tc.data != "" {
			dataParam = tc.data
		}
		if tc.contentKeyID != "" {
			keyParam = tc.contentKeyID
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, event, event_data, content_key_id, created_at)
			VALUES ($1, $2, $3, $4, 'line', $5, $6::jsonb, $7, $8)
			RETURNING id
		`, threadID, userID, tc.kind, authorParam, tc.event, dataParam, keyParam, now.Add(time.Duration(i)*time.Second)).Scan(&ids[i]); err != nil {
			t.Fatalf("seed %s: %v", tc.name, err)
		}
	}

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate 000113: %v", err)
	}
	checkRows := func(pass string) {
		t.Helper()
		for i, tc := range cases {
			var got bool
			if err := pool.QueryRow(ctx, `SELECT silent FROM messages WHERE id = $1`, ids[i]).Scan(&got); err != nil {
				t.Fatalf("%s: read %s: %v", pass, tc.name, err)
			}
			if got != tc.wantSilent {
				t.Errorf("%s: %s: silent = %v, want %v", pass, tc.name, got, tc.wantSilent)
			}
			if tc.contentKeyID == "" {
				wantDomain := domain.IsSilentSystemMessage(tc.kind, tc.event, []byte(tc.data))
				if got != wantDomain {
					t.Errorf("%s: %s: migration silent = %v disagrees with domain %v", pass, tc.name, got, wantDomain)
				}
			}
		}
	}
	checkRows("first run")

	// A post-migration encrypted silent row written with silent = TRUE must
	// keep silent = TRUE if the migration is re-run.
	var postEncryptedSilentID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, content_key_id, silent, created_at)
		VALUES ($1, $2, 'system', 'sealed', 'invited', '"sealed-payload"'::jsonb, 'k1', TRUE, $3)
		RETURNING id
	`, threadID, userID, now.Add(time.Minute)).Scan(&postEncryptedSilentID); err != nil {
		t.Fatalf("seed post-migration encrypted silent row: %v", err)
	}

	rawSQL, err := fs.ReadFile(migrations.FS, "000113_message_silent.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(rawSQL)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	checkRows("second run")

	var stillSilent bool
	if err := pool.QueryRow(ctx, `SELECT silent FROM messages WHERE id = $1`, postEncryptedSilentID).Scan(&stillSilent); err != nil {
		t.Fatalf("read post-migration encrypted silent row: %v", err)
	}
	if !stillSilent {
		t.Errorf("second run cleared silent on post-migration encrypted silent row")
	}
}
