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

func TestAccountKindMigration000140(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000140_")); err != nil {
		t.Fatalf("migrate pre-000140: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, state) VALUES
			('owner', 'Owner', 'owner@example.test', TRUE, 'active'),
			('member', 'Member', 'member@example.test', FALSE, 'suspended')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	accounts := func() string {
		t.Helper()
		var rows string
		if err := pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(u) - 'kind' ORDER BY u.id)::text FROM users u`).Scan(&rows); err != nil {
			t.Fatalf("read users: %v", err)
		}
		return rows
	}
	before := accounts()

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000140: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000140_account_kind.sql")
	if err != nil {
		t.Fatalf("read 000140: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000140: %v", err)
	}
	if after := accounts(); after != before {
		t.Fatalf("accounts changed:\nbefore: %s\nafter:  %s", before, after)
	}
	var persons int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE kind = 'person'`).Scan(&persons); err != nil || persons != 2 {
		t.Fatalf("persons = %d, %v; want 2", persons, err)
	}

	for name, insert := range map[string]string{
		"person without e-mail": `INSERT INTO users (login, display_name) VALUES ('no-mail', 'No Mail')`,
		"e-mail taken":          `INSERT INTO users (login, display_name, email) VALUES ('twin', 'Twin', 'owner@example.test')`,
		"unknown kind":          `INSERT INTO users (login, display_name, email, kind) VALUES ('robot', 'Robot', 'robot@example.test', 'robot')`,
	} {
		if _, err := pool.Exec(ctx, insert); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	repo := postgres.NewAuthRepo(pool)
	for _, login := range []string{"admin-a", "admin-b"} {
		created, err := repo.CreateUser(ctx, domain.User{Login: login, DisplayName: login, PlatformAdmin: true, Kind: domain.AccountKindAdministration})
		if err != nil {
			t.Fatalf("create %s: %v", login, err)
		}
		read, err := repo.GetUserByLogin(ctx, login)
		if err != nil || read.ID != created.ID || read.Kind != domain.AccountKindAdministration || read.Email != "" {
			t.Fatalf("read %s = %+v, %v; created %+v", login, read, err, created)
		}
		profile, err := postgres.NewUIRepo(pool).GetUserProfile(ctx, created.ID)
		if err != nil || profile.User.Kind != domain.AccountKindAdministration {
			t.Fatalf("profile of %s = %+v, %v", login, profile.User, err)
		}
	}
	person, err := repo.CreateUser(ctx, domain.User{Login: "new-person", DisplayName: "New", Email: "new@example.test"})
	if err != nil || person.Kind != domain.AccountKindPerson {
		t.Fatalf("default kind = %q, %v; want person", person.Kind, err)
	}
	if _, err := repo.CreateUser(ctx, domain.User{Login: "no-mail", DisplayName: "No Mail"}); err == nil {
		t.Fatal("a person without e-mail was created")
	}
}
