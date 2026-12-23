package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestAuthRepoKeepOnlyUISession(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seedUser := func(login string) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email)
			VALUES ($1, $1, $2) RETURNING id
		`, login, login+"@example.test").Scan(&id); err != nil {
			t.Fatalf("seed user %s: %v", login, err)
		}
		return id
	}
	alice, bob := seedUser("alice-code"), seedUser("bob-code")
	kept, other, bobs := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	for hash, userID := range map[string]int64{kept: alice, other: alice, bobs: bob} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO ui_sessions (token_hash, user_id, short_code, expires_at)
			VALUES ($1, $2, TRUE, now() + interval '1 day')
		`, hash, userID); err != nil {
			t.Fatalf("seed session: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO auth_factors (user_id, kind, data, credential_id)
		VALUES ($1, 'passkey', '{}', 'credential-1')
	`, alice); err != nil {
		t.Fatalf("seed passkey: %v", err)
	}

	repo := postgres.NewAuthRepo(pool)
	if _, err := repo.LockCodeAuthFactor(ctx, alice); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("lock without a code = %v, want not found", err)
	}
	if err := repo.UpsertCodeAuthFactor(ctx, alice, []byte(`{"alg": "scrypt"}`)); err != nil {
		t.Fatalf("seed code: %v", err)
	}
	stored, err := repo.GetCodeAuthFactor(ctx, alice)
	if err != nil {
		t.Fatalf("read code: %v", err)
	}
	locked, err := repo.LockCodeAuthFactor(ctx, alice)
	if err != nil || !bytes.Equal(locked, stored) {
		t.Fatalf("locked = %q (%v), want what was read: %q", locked, err, stored)
	}

	if err := repo.KeepOnlyUISession(ctx, alice, kept); err != nil {
		t.Fatalf("keep only: %v", err)
	}

	shortCode := map[string]bool{}
	rows, err := pool.Query(ctx, `SELECT token_hash, short_code FROM ui_sessions`)
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		var short bool
		if err := rows.Scan(&hash, &short); err != nil {
			t.Fatalf("scan: %v", err)
		}
		shortCode[hash] = short
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(shortCode) != 2 || shortCode[kept] || !shortCode[bobs] {
		t.Fatalf("sessions left (hash: short code) = %v", shortCode)
	}
	var passkeys int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM auth_factors WHERE user_id = $1 AND kind = 'passkey'`, alice).Scan(&passkeys); err != nil {
		t.Fatalf("count passkeys: %v", err)
	}
	if passkeys != 1 {
		t.Fatalf("passkeys = %d, want 1", passkeys)
	}
}
