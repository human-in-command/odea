package postgres_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestGatewayReadsFollowIssuerState(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	setState := func(userID int64, state string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE users SET state = $1 WHERE id = $2`, state, userID); err != nil {
			t.Fatalf("set user state: %v", err)
		}
	}
	user := func(login string) int64 {
		return seedID(`INSERT INTO users (login, display_name, email, state) VALUES ($1, $1, $2, 'active') RETURNING id`, login, login+"@example.test")
	}
	first, second := user("iss-first"), user("iss-second")
	repo := postgres.NewContentRepo(pool)
	lookup := postgres.NewGatewayRepo(pool)
	agent, err := repo.EnsureGuestAgent(ctx, first, "guest-issuer", now)
	if err != nil {
		t.Fatalf("EnsureGuestAgent: %v", err)
	}
	thread := seedID(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Issuer thread', $1, 'personal', $2) RETURNING id`, agent, first)
	gateway := func(key string, issuer *int64) int64 {
		return seedID(`INSERT INTO gateways (thread_id, name, agent_id, salt, code_hash, token_hash, created_by, created_by_user_id, expires_at)
			VALUES ($1, 'Visitor', $2, 'salt', $3, $4, 'iss-first', $5, $6) RETURNING id`,
			thread, agent, "code-"+key, "token-"+key, issuer, now.Add(24*time.Hour))
	}
	known, unknown := gateway("known", &first), gateway("unknown", nil)

	check := func(step, key string, id int64, want bool) {
		t.Helper()
		byToken, err := lookup.GetGatewayByTokenHash(ctx, "token-"+key)
		if err != nil {
			t.Fatalf("%s: by token: %v", step, err)
		}
		byCode, err := repo.GetGatewayByCodeHash(ctx, "code-"+key)
		if err != nil {
			t.Fatalf("%s: by code: %v", step, err)
		}
		byID, err := repo.GetGatewayByID(ctx, id)
		if err != nil {
			t.Fatalf("%s: by id: %v", step, err)
		}
		if byToken.IssuerSuspended != want || byCode.IssuerSuspended != want || byID.IssuerSuspended != want {
			t.Fatalf("%s: %s token=%v code=%v id=%v, want %v", step, key,
				byToken.IssuerSuspended, byCode.IssuerSuspended, byID.IssuerSuspended, want)
		}
	}
	for _, state := range []string{"active", "suspended", "active"} {
		setState(first, state)
		check(state, "known", known, state == "suspended")
		check(state, "unknown", unknown, state == "suspended")
	}

	setState(first, "suspended")
	withHistory := true
	for _, tc := range []struct {
		id      int64
		history *bool
	}{{known, nil}, {unknown, &withHistory}} {
		rearmed, err := repo.RearmGateway(ctx, thread, tc.id, "salt-2", "code-rearmed-"+strconv.FormatInt(tc.id, 10), now.Add(48*time.Hour), tc.history, nil, second)
		if err != nil {
			t.Fatalf("RearmGateway: %v", err)
		}
		if rearmed.IssuerSuspended || rearmed.CreatedByUserID == nil || *rearmed.CreatedByUserID != second {
			t.Fatalf("rearmed by an active member: %+v", rearmed)
		}
	}
	setState(second, "suspended")
	if again, err := repo.GetGatewayByID(ctx, known); err != nil || !again.IssuerSuspended {
		t.Fatalf("access rearmed by the second member: %+v, err = %v", again, err)
	}
}
