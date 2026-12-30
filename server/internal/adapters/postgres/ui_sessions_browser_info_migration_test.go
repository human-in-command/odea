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
	"odea/server/internal/domain"
)

func TestUISessionsBrowserInfoMigration000143(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000143_")); err != nil {
		t.Fatalf("migrate pre-000143: %v", err)
	}
	var alice, bob int64
	for login, id := range map[string]*int64{"alice-browsers": &alice, "bob-browsers": &bob} {
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email)
			VALUES ($1, $1, $2) RETURNING id
		`, login, login+"@example.test").Scan(id); err != nil {
			t.Fatalf("seed user %s: %v", login, err)
		}
	}
	oldHash := strings.Repeat("a", 64)
	if _, err := pool.Exec(ctx, `
		INSERT INTO ui_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '1 day')
	`, oldHash, alice); err != nil {
		t.Fatalf("seed old session: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000143: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000143_ui_sessions_browser_info.sql")
	if err != nil {
		t.Fatalf("read 000143: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000143: %v", err)
	}

	repo := postgres.NewAuthRepo(pool)
	now := time.Now().UTC()
	currentHash, bobHash := strings.Repeat("b", 64), strings.Repeat("c", 64)
	for hash, userID := range map[string]int64{currentHash: alice, bobHash: bob} {
		if err := repo.CreateUISession(ctx, domain.UISession{
			TokenHash: hash, UserID: userID, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
			Browser: "curl/8.5.0", IP: "203.0.113.7",
		}); err != nil {
			t.Fatalf("create session: %v", err)
		}
	}

	items, err := repo.ListBrowserSessions(ctx, alice, currentHash, now)
	if err != nil || len(items) != 2 {
		t.Fatalf("list = %+v, %v", items, err)
	}
	current, old := items[0], items[1]
	if !current.Current || current.Browser != "curl/8.5.0" || current.IP != "203.0.113.7" || current.LastUsedOn == nil {
		t.Fatalf("current = %+v", current)
	}
	if old.Current || old.ID <= 0 || old.ID == current.ID || old.Browser != "" || old.LastUsedOn != nil {
		t.Fatalf("session opened before the migration = %+v", old)
	}

	tomorrow := domain.UseDay(now).AddDate(0, 0, 1)
	for _, day := range []time.Time{tomorrow, domain.UseDay(now)} {
		if err := repo.RecordBrowserSessionUse(ctx, currentHash, day); err != nil {
			t.Fatalf("record use: %v", err)
		}
	}
	session, _, err := repo.GetUISessionByTokenHash(ctx, currentHash)
	if err != nil || session.LastUsedOn == nil || !session.LastUsedOn.Equal(tomorrow) {
		t.Fatalf("day of use = %+v, %v: it never goes back", session.LastUsedOn, err)
	}

	bobItems, err := repo.ListBrowserSessions(ctx, bob, bobHash, now)
	if err != nil || len(bobItems) != 1 {
		t.Fatalf("bob list = %+v, %v", bobItems, err)
	}
	if found, err := repo.DeleteOtherBrowserSession(ctx, alice, bobItems[0].ID, currentHash); err != nil || found {
		t.Fatalf("closing someone else's session = %v, %v", found, err)
	}
	if found, err := repo.DeleteOtherBrowserSession(ctx, alice, current.ID, currentHash); err != nil || found {
		t.Fatalf("closing the asking session = %v, %v", found, err)
	}
	if count, err := repo.DeleteOtherBrowserSessions(ctx, alice, currentHash); err != nil || count != 1 {
		t.Fatalf("closing the others = %d, %v", count, err)
	}
	if _, _, err := repo.GetUISessionByTokenHash(ctx, oldHash); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("signed-out session = %v, want not found", err)
	}
	if _, _, err := repo.GetUISessionByTokenHash(ctx, bobHash); err != nil {
		t.Fatalf("the other account keeps its session: %v", err)
	}
}
