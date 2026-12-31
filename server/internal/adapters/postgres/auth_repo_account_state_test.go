package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestTwoAdministratorsSuspendingEachOtherKeepOne(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := postgres.NewAuthRepo(pool)
	factor, err := shared.HashPersonalCode("the admin code")
	if err != nil {
		t.Fatalf("hash code: %v", err)
	}
	seedAdmin := func(login, hash string) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email, platform_admin)
			VALUES ($1, $1, $2, TRUE) RETURNING id
		`, login, login+"@example.test").Scan(&id); err != nil {
			t.Fatalf("seed admin %s: %v", login, err)
		}
		if err := repo.UpsertCodeAuthFactor(ctx, id, factor); err != nil {
			t.Fatalf("seed code %s: %v", login, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO ui_sessions (token_hash, user_id, short_code, expires_at)
			VALUES ($1, $2, FALSE, now() + interval '1 day')
		`, hash, id); err != nil {
			t.Fatalf("seed session %s: %v", login, err)
		}
		return id
	}
	first := seedAdmin("first-admin", strings.Repeat("a", 64))
	second := seedAdmin("second-admin", strings.Repeat("b", 64))

	service := authapp.NewService(postgres.NewTxManager(pool),
		authapp.Stores{AccountStates: repo}, ports.RealClock{})
	suspend := func(actor, target int64, done chan<- error) {
		_, err := service.SetAccountState(ctx, domain.AccountStateRequest{
			ActorUserID: actor, TargetUserID: target,
			Next: domain.OrgAccountStateSuspended, Confirmed: true,
		})
		done <- err
	}
	done := make(chan error, 2)
	go suspend(first, second, done)
	go suspend(second, first, done)

	succeeded := 0
	for range 2 {
		err := <-done
		var refusal *domain.Refusal
		switch {
		case err == nil:
			succeeded++
		case !errors.As(err, &refusal) || refusal.Code != apiv3.CodeLastAdmin:
			t.Fatalf("suspend = %v, want success or last_admin", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d suspensions went through, want 1", succeeded)
	}
	var active, sessions, audited int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM users WHERE platform_admin AND state = 'active'),
		       (SELECT COUNT(*) FROM ui_sessions),
		       (SELECT COUNT(*) FROM audit_log WHERE action = 'user.disable')
	`).Scan(&active, &sessions, &audited); err != nil {
		t.Fatalf("read outcome: %v", err)
	}
	if active != 1 || sessions != 1 || audited != 1 {
		t.Fatalf("active admins = %d, sessions = %d, audit entries = %d, want 1 each", active, sessions, audited)
	}
}
