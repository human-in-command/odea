package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestContentEncryptionDefaultMigration000122PopulatedDBStaysOff(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000122_")); err != nil {
		t.Fatalf("migrate pre-000122: %v", err)
	}

	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('upgrade_u', 'Upgrade User', 'upgrade@example.test', 'active')
		RETURNING id
	`).Scan(&userID); err != nil || userID <= 0 {
		t.Fatalf("seed pre-000122 user: id=%d err=%v", userID, err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000122: %v", err)
	}

	var stored string
	if err := pool.QueryRow(ctx, `
		SELECT value FROM platform_settings WHERE key = $1
	`, domain.PlatformSettingContentEncryptionDefault).Scan(&stored); err != nil {
		t.Fatalf("read stored default: %v", err)
	}
	if stored != string(domain.ContentEncryptionOff) {
		t.Fatalf("stored default on upgraded DB = %q, want off", stored)
	}

	resolved, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, false, domain.ContentEncryptionOff, domain.ContentKeyLasting,
	)
	if err != nil || resolved != domain.ContentEncryptionOff {
		t.Fatalf("upgraded install resolved = (%q, %v), want off", resolved, err)
	}

	overrideOn, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, true, domain.ContentEncryptionOn, domain.ContentKeyLasting,
	)
	if err != nil || overrideOn != domain.ContentEncryptionOn {
		t.Fatalf("explicit on override = (%q, %v), want on", overrideOn, err)
	}

	body, err := fs.ReadFile(migrations.FS, "000122_content_encryption_default.sql")
	if err != nil {
		t.Fatalf("read 000122: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000122 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000122 SQL: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000122_content_encryption_default.sql'`); err != nil {
		t.Fatalf("forget 000122: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("re-apply 000122: %v", err)
	}
}

func TestContentEncryptionDefaultMigration000122FreshInstallDefaultsOn(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate fresh DB: %v", err)
	}

	var stored string
	err := pool.QueryRow(ctx, `
		SELECT value FROM platform_settings WHERE key = $1
	`, domain.PlatformSettingContentEncryptionDefault).Scan(&stored)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("fresh DB setting before startup = (%q, %v), want ErrNoRows", stored, err)
	}

	ephemeralMode, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, false, domain.ContentEncryptionOff, domain.ContentKeyEphemeral,
	)
	if err != nil || ephemeralMode != domain.ContentEncryptionOff {
		t.Fatalf("fresh DB with ephemeral key = (%q, %v), want off", ephemeralMode, err)
	}
	err = pool.QueryRow(ctx, `
		SELECT value FROM platform_settings WHERE key = $1
	`, domain.PlatformSettingContentEncryptionDefault).Scan(&stored)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("ephemeral boot must not pin off, got (%q, %v)", stored, err)
	}

	durableMode, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, false, domain.ContentEncryptionOff, domain.ContentKeyLasting,
	)
	if err != nil || durableMode != domain.ContentEncryptionOn {
		t.Fatalf("fresh DB with durable key = (%q, %v), want on", durableMode, err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT value FROM platform_settings WHERE key = $1
	`, domain.PlatformSettingContentEncryptionDefault).Scan(&stored); err != nil || stored != string(domain.ContentEncryptionOn) {
		t.Fatalf("persisted fresh default = (%q, %v), want on", stored, err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('fresh_owner', 'Fresh Owner', 'fresh-owner@example.test', 'active')
	`); err != nil {
		t.Fatalf("seed fresh user: %v", err)
	}
	afterRestart, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, false, domain.ContentEncryptionOff, domain.ContentKeyLasting,
	)
	if err != nil || afterRestart != domain.ContentEncryptionOn {
		t.Fatalf("fresh DB after restart = (%q, %v), want on", afterRestart, err)
	}
	if _, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, false, domain.ContentEncryptionOff, domain.ContentKeyEphemeral,
	); err == nil {
		t.Fatal("expected error when starting persisted-on install without durable key")
	}
	explicitOff, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, true, domain.ContentEncryptionOff, domain.ContentKeyLasting,
	)
	if err != nil || explicitOff != domain.ContentEncryptionOff {
		t.Fatalf("explicit off on fresh DB = (%q, %v), want off", explicitOff, err)
	}
}
