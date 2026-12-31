package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestAccountAccessLinksMigration000147(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000147_")); err != nil {
		t.Fatalf("migrate pre-000147: %v", err)
	}
	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('recovered', 'Recovered', 'recovered@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	record := func(method string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO ui_logins (ok, user_id, ip, origin, method) VALUES (TRUE, $1, '192.0.2.10', 'lan', $2)
		`, userID, method)
		return err
	}
	if err := record("code"); err != nil {
		t.Fatalf("seed sign-in: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000147: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000147_access_links.sql")
	if err != nil {
		t.Fatalf("read 000147: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000147: %v", err)
	}
	for _, method := range domain.AllLoginMethods() {
		if err := record(string(method)); err != nil {
			t.Fatalf("record %s: %v", method, err)
		}
	}
	withoutClient := func(method string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO ui_logins (ok, user_id, ip, origin, method) VALUES (TRUE, $1, '', '', $2)
		`, userID, method)
		return err
	}
	if err := withoutClient("access_link_created"); err != nil {
		t.Fatalf("creation without a client: %v", err)
	}
	if err := withoutClient("code"); err == nil {
		t.Fatal("sign-in without an address accepted")
	}
	if err := record("unknown"); err == nil {
		t.Fatal("unknown method accepted")
	}
	insert := func(hash string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO access_links (token_hash, user_id, created_by_user_id, expires_at)
			VALUES ($1, $2, $2, now() + interval '1 day')
		`, strings.Repeat(hash, 64), userID)
		return err
	}
	if err := insert("a"); err != nil {
		t.Fatalf("first link: %v", err)
	}
	if err := insert("b"); err == nil {
		t.Fatal("second pending link accepted")
	}
}

func TestTwoUsesOfAnAccessLinkGiveOneSuccess(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := func(login string, admin bool) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email, platform_admin)
			VALUES ($1, $1, $2, $3) RETURNING id
		`, login, login+"@example.test", admin).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", login, err)
		}
		return id
	}
	admin, member := seed("root-admin", true), seed("recovered", false)
	if _, err := pool.Exec(ctx, `
		INSERT INTO ui_sessions (token_hash, user_id, short_code, expires_at)
		VALUES (repeat('c', 64), $1, FALSE, now() + interval '1 day')
	`, member); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	repo := postgres.NewAuthRepo(pool)
	service := authapp.NewService(postgres.NewTxManager(pool), authapp.Stores{
		Sessions: repo, PasskeySecurity: repo, AccountStates: repo, AccessLinks: repo, AccessLinkAudit: repo,
	}, ports.RealClock{})
	factor, err := shared.HashPersonalCode("the administrator code")
	if err != nil {
		t.Fatalf("hash code: %v", err)
	}
	if err := repo.UpsertCodeAuthFactor(ctx, admin, factor); err != nil {
		t.Fatalf("seed code: %v", err)
	}
	created, err := service.CreateAccessLink(ctx, authapp.AccessLinkRequest{
		ActorUserID: admin, ActorLogin: "root-admin", CurrentCode: "the administrator code", TargetUserID: member, RemoteIP: "192.0.2.10",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := service.RedeemAccessLink(ctx, authapp.AccessLinkRedemption{Token: created.Token, NewCode: "a new personal code", RemoteIP: "192.0.2.11"})
			done <- err
		}()
	}
	succeeded := 0
	for range 2 {
		err := <-done
		var refusal *domain.Refusal
		switch {
		case err == nil:
			succeeded++
		case !errors.As(err, &refusal) || refusal.Code != apiv3.CodeInvalidAccessLink:
			t.Fatalf("use = %v, want success or invalid_access_link", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d uses went through, want 1", succeeded)
	}
	var sessions, alerts, logged, audited int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM ui_sessions WHERE user_id = $1),
		       (SELECT COUNT(*) FROM ui_factor_alerts WHERE user_id = $1 AND action = 'changed'),
		       (SELECT COUNT(*) FROM ui_logins WHERE user_id = $1 AND ok AND actor_user_id = $2 AND (method = 'access_link' AND ip <> '' OR method = 'access_link_created' AND ip = '' AND origin = '' AND browser = '')),
		       (SELECT COUNT(*) FROM audit_log WHERE action IN ('access_link.create', 'access_link.use') AND object_id = $1)
	`, member, admin).Scan(&sessions, &alerts, &logged, &audited); err != nil {
		t.Fatalf("read outcome: %v", err)
	}
	if sessions != 0 || alerts != 1 || logged != 2 || audited != 2 {
		t.Fatalf("sessions = %d, alerts = %d, log entries = %d, audit entries = %d; want 0, 1, 2, 2", sessions, alerts, logged, audited)
	}
	signIns, err := repo.ListJournalSignIns(ctx, domain.JournalMaxLimit)
	if err != nil || len(signIns) != 0 {
		t.Fatalf("the use of a link must be one journal entry, an action: sign-ins = %+v, %v", signIns, err)
	}
}
