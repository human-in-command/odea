package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestSetToolAccountSuspendedChoiceSingleSubscription(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('sub-susp', 'Sub Susp', 'sub-susp@example.test', 'active') RETURNING id`)
	newAcc := func(label, key string) int64 {
		return one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier)
			VALUES ($1, 'anthropic', $2, 'subscription', $3, 'paid') RETURNING id`, userID, label, key)
	}
	accA := newAcc("Claude Max", "anthropic:plan-a")
	accB := newAcc("Anthropic API", "anthropic:api-b")

	repo := postgres.NewUIRepo(pool)
	readChoice := func(accID int64) (exists bool, state string, switches bool) {
		t.Helper()
		err := pool.QueryRow(ctx, `
			SELECT state, switches_sessions
			FROM tool_account_choices
			WHERE tool_account_id = $1 AND kind = 'suspended'
		`, accID).Scan(&state, &switches)
		if err != nil {
			return false, "", false
		}
		return true, state, switches
	}

	if err := repo.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
		OwnerUserID: userID, AccountID: accA, State: "confirmed", DecidedAt: now, DecidedBy: "owner",
	}); err != nil {
		t.Fatalf("suspend A: %v", err)
	}
	if ok, st, sw := readChoice(accA); !ok || st != "confirmed" || !sw {
		t.Fatalf("accA after suspend = (exists=%v state=%q switches=%v), want confirmed/true", ok, st, sw)
	}
	if ok, st, sw := readChoice(accB); ok {
		t.Fatalf("sibling accB must remain untouched, got state=%q switches=%v", st, sw)
	}

	accC := newAcc("Anthropic Alt", "anthropic:api-c")
	if ok, st, sw := readChoice(accC); ok {
		t.Fatalf("newly added accC must not be suspended, got state=%q switches=%v", st, sw)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_by, switches_sessions)
		VALUES ($1, 'suspended', 'confirmed', 'legacy', FALSE)
	`, accB); err != nil {
		t.Fatalf("seed legacy suspension on B: %v", err)
	}
	if err := repo.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
		OwnerUserID: userID, AccountID: accB, State: "confirmed", DecidedAt: now.Add(time.Minute), DecidedBy: "owner",
	}); err != nil {
		t.Fatalf("re-suspend B: %v", err)
	}
	if ok, st, sw := readChoice(accB); !ok || st != "confirmed" || sw {
		t.Fatalf("re-suspending legacy B must preserve switches_sessions=false, got (exists=%v state=%q switches=%v)", ok, st, sw)
	}

	if err := repo.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
		OwnerUserID: userID, AccountID: accA, State: "excluded", DecidedAt: now.Add(2 * time.Minute), DecidedBy: "owner",
	}); err != nil {
		t.Fatalf("resume A: %v", err)
	}
	if ok, st, sw := readChoice(accA); !ok || st != "excluded" || sw {
		t.Fatalf("accA after resume = (exists=%v state=%q switches=%v), want excluded/false", ok, st, sw)
	}
	if ok, st, _ := readChoice(accB); !ok || st != "confirmed" {
		t.Fatalf("accB must stay confirmed when A resumes, got (exists=%v state=%q)", ok, st)
	}
	if ok, _, _ := readChoice(accC); ok {
		t.Fatal("accC must remain untouched")
	}

	if err := repo.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
		OwnerUserID: userID, AccountID: accB, State: "excluded", DecidedAt: now.Add(3 * time.Minute), DecidedBy: "owner",
	}); err != nil {
		t.Fatalf("resume B: %v", err)
	}
	if err := repo.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
		OwnerUserID: userID, AccountID: accB, State: "confirmed", DecidedAt: now.Add(4 * time.Minute), DecidedBy: "owner",
	}); err != nil {
		t.Fatalf("suspend B again: %v", err)
	}
	if ok, st, sw := readChoice(accB); !ok || st != "confirmed" || !sw {
		t.Fatalf("accB after resume+suspend = (exists=%v state=%q switches=%v), want confirmed/true", ok, st, sw)
	}
}
