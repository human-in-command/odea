package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func seedReconnectOwnerAndMachine(ctx context.Context, t *testing.T, pool *pgxpool.Pool, login, machineName string) (int64, int64) {
	t.Helper()
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ($1, $1, $1 || '@example.test')
		RETURNING id
	`, login).Scan(&userID); err != nil {
		t.Fatalf("seed user %s: %v", login, err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, $2, 'machine')
		RETURNING id
	`, userID, machineName).Scan(&machineID); err != nil {
		t.Fatalf("seed machine %s: %v", machineName, err)
	}
	return userID, machineID
}

func assertReconnectSchemaColumns(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	type colInfo struct {
		dataType   string
		isNullable string
		colDefault *string
	}
	rows, err := pool.Query(ctx, `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = 'reconnect_streams'
	`)
	if err != nil {
		t.Fatalf("inspect reconnect_streams columns: %v", err)
	}
	defer rows.Close()

	cols := map[string]colInfo{}
	for rows.Next() {
		var name string
		var info colInfo
		if err := rows.Scan(&name, &info.dataType, &info.isNullable, &info.colDefault); err != nil {
			t.Fatalf("scan reconnect_streams column: %v", err)
		}
		cols[name] = info
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate reconnect_streams columns: %v", err)
	}

	if machineCol, ok := cols["machine_id"]; !ok || machineCol.isNullable != "YES" {
		t.Fatalf("machine_id = %+v (present=%v), want nullable", machineCol, ok)
	}
	if cardCol, ok := cols["card_id"]; !ok || cardCol.dataType != "bigint" || cardCol.isNullable != "YES" {
		t.Fatalf("card_id = %+v (present=%v), want nullable bigint", cardCol, ok)
	}
	if expCol, ok := cols["expires_at"]; !ok || expCol.isNullable != "NO" || expCol.colDefault == nil {
		t.Fatalf("expires_at = %+v (present=%v), want NOT NULL with default", expCol, ok)
	}
}

func rerunMigration000111(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	body, err := fs.ReadFile(migrations.FS, "000111_reconnect_streams_schema.sql")
	if err != nil {
		t.Fatalf("read 000111: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000111: %v", err)
	}
}

func TestReconnectStreamsSchemaMigration000111(t *testing.T) {
	createdAt := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

	t.Run("from_clean_migrations", func(t *testing.T) {
		pool, _ := startTestPostgres(t)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000111_")); err != nil {
			t.Fatalf("migrate pre-000111: %v", err)
		}
		userID, machineID := seedReconnectOwnerAndMachine(ctx, t, pool, "reconnect-clean", "box-clean")
		if _, err := pool.Exec(ctx, `
			INSERT INTO reconnect_streams (id, machine_id, owner_user_id, tool, step, created_at, updated_at)
			VALUES ('rc-pre-clean', $1, $2, 'codex', 'request', $3, $3)
		`, machineID, userID, createdAt); err != nil {
			t.Fatalf("seed pre-000111 reconnect stream: %v", err)
		}

		if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("migrate 000111: %v", err)
		}
		assertReconnectSchemaColumns(ctx, t, pool)

		var preCardID *int64
		var preExpires time.Time
		if err := pool.QueryRow(ctx, `
			SELECT card_id, expires_at FROM reconnect_streams WHERE id = 'rc-pre-clean'
		`).Scan(&preCardID, &preExpires); err != nil {
			t.Fatalf("read pre-existing row: %v", err)
		}
		wantPreExpires := createdAt.Add(15 * time.Minute)
		if preCardID != nil || !preExpires.Equal(wantPreExpires) {
			t.Fatalf("pre-existing row card_id=%v expires_at=%v, want nil and %v", preCardID, preExpires, wantPreExpires)
		}

		now := createdAt.Add(time.Hour)
		wantNoMachineExp := now.Add(15 * time.Minute)
		uiRepo := postgres.NewUIRepo(pool)
		if err := uiRepo.CreateReconnectStream(ctx, uiports.CreateReconnectStreamParams{
			ID:          "rc-no-machine",
			OwnerUserID: userID,
			MachineID:   nil,
			CardID:      42,
			Tool:        "claude",
			Now:         now,
			ExpiresAt:   wantNoMachineExp,
		}); err != nil {
			t.Fatalf("CreateReconnectStream without machine: %v", err)
		}
		view, err := uiRepo.GetReconnectStream(ctx, "rc-no-machine", userID)
		if err != nil {
			t.Fatalf("GetReconnectStream without machine: %v", err)
		}
		if view.Tool != "claude" || view.Step != "request" || !view.ExpiresAt.Equal(wantNoMachineExp) {
			t.Fatalf("GetReconnectStream = %+v, want tool=claude step=request expires_at=%v", view, wantNoMachineExp)
		}
		listed, err := uiRepo.ListUIReconnects(ctx, userID)
		if err != nil {
			t.Fatalf("ListUIReconnects: %v", err)
		}
		if len(listed) != 2 || listed[0].ID != "rc-no-machine" || listed[0].MachineID != nil {
			t.Fatalf("ListUIReconnects = %+v, want machine-less row first", listed)
		}

		orchRepo := postgres.NewOrchestrationRepo(pool)
		if _, err := orchRepo.UpsertReconnectStream(ctx, domain.ReconnectStream{
			ID:          "rc-orch",
			MachineID:   machineID,
			OwnerUserID: userID,
			Tool:        "codex",
			Step:        "request",
			UpdatedAt:   now,
		}); err != nil {
			t.Fatalf("UpsertReconnectStream: %v", err)
		}
		if orchView, err := uiRepo.GetReconnectStream(ctx, "rc-orch", userID); err != nil || orchView.ExpiresAt.IsZero() {
			t.Fatalf("GetReconnectStream(rc-orch) = %+v, err=%v", orchView, err)
		}
		if noMachStream, err := orchRepo.GetReconnectStreamByID(ctx, "rc-no-machine"); err != nil || noMachStream.MachineID != 0 {
			t.Fatalf("GetReconnectStreamByID(rc-no-machine) = %+v, err=%v", noMachStream, err)
		}

		rerunMigration000111(ctx, t, pool)
		if err := pool.QueryRow(ctx, `SELECT expires_at FROM reconnect_streams WHERE id = 'rc-pre-clean'`).Scan(&preExpires); err != nil {
			t.Fatalf("re-read pre-existing row: %v", err)
		}
		if !preExpires.Equal(wantPreExpires) {
			t.Fatalf("expires_at after re-run = %v, want %v", preExpires, wantPreExpires)
		}
	})

	t.Run("from_legacy_runtime_ddl", func(t *testing.T) {
		pool, _ := startTestPostgres(t)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000111_")); err != nil {
			t.Fatalf("migrate pre-000111: %v", err)
		}
		userID, machineID := seedReconnectOwnerAndMachine(ctx, t, pool, "reconnect-legacy", "box-legacy")

		if _, err := pool.Exec(ctx, `
			ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS card_id BIGINT;
			ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS pasted_code TEXT;
			ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ DEFAULT (now() + interval '15 minutes');
		`); err != nil {
			t.Fatalf("apply legacy runtime DDL: %v", err)
		}
		customExpiry := time.Date(2026, 12, 28, 11, 30, 0, 0, time.UTC)
		if _, err := pool.Exec(ctx, `
			INSERT INTO reconnect_streams (id, machine_id, owner_user_id, card_id, tool, step, pasted_code, created_at, updated_at, expires_at)
			VALUES
				('rc-prod-card', $1, $2, 77, 'claude', 'done', NULL, $3, $3, $4),
				('rc-prod-null-exp', $1, $2, 88, 'codex', 'expired', NULL, $3, $3, NULL)
		`, machineID, userID, createdAt, customExpiry); err != nil {
			t.Fatalf("seed legacy reconnect rows: %v", err)
		}

		if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("migrate 000111 over legacy schema: %v", err)
		}
		assertReconnectSchemaColumns(ctx, t, pool)

		checkRow := func(id string, wantCard int64, wantExp time.Time) {
			t.Helper()
			var cardID *int64
			var expiresAt time.Time
			if err := pool.QueryRow(ctx, `
				SELECT card_id, expires_at FROM reconnect_streams WHERE id = $1
			`, id).Scan(&cardID, &expiresAt); err != nil {
				t.Fatalf("read %s: %v", id, err)
			}
			if cardID == nil || *cardID != wantCard || !expiresAt.Equal(wantExp) {
				t.Fatalf("%s card_id=%v expires_at=%v, want %d and %v", id, cardID, expiresAt, wantCard, wantExp)
			}
		}
		checkRow("rc-prod-card", 77, customExpiry)
		checkRow("rc-prod-null-exp", 88, createdAt.Add(15*time.Minute))

		rerunMigration000111(ctx, t, pool)
		checkRow("rc-prod-card", 77, customExpiry)
		checkRow("rc-prod-null-exp", 88, createdAt.Add(15*time.Minute))
	})
}
