package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestPresenceLocalProofMigration000073 upgrades a populated database: the
// nullable local_proof column is added, a legacy presence keeps NULL, an empty
// proof is refused, and running the migrations again changes nothing.
func TestPresenceLocalProofMigration000073(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000073_")); err != nil {
		t.Fatalf("migrate pre-000073: %v", err)
	}
	var userID, machID, repoID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('proof-owner', 'Proof Owner', 'proof@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-proof', 'machine') RETURNING id
	`, userID).Scan(&machID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name, status, current_version)
		VALUES ($1, 'example.test/proof/app', 'proof-app', 'active', 0) RETURNING id
	`, userID).Scan(&repoID); err != nil {
		t.Fatalf("seed repository: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO repository_presences (repository_id, machine_id, path, updated_by)
		VALUES ($1, $2, '/home/a/app', 'legacy')
	`, repoID, machID); err != nil {
		t.Fatalf("seed legacy presence: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000073: %v", err)
	}
	var proof *string
	if err := pool.QueryRow(ctx, `SELECT local_proof FROM repository_presences WHERE repository_id = $1`, repoID).Scan(&proof); err != nil {
		t.Fatalf("read legacy proof: %v", err)
	}
	if proof != nil {
		t.Fatalf("legacy presence proof = %q, want NULL", *proof)
	}
	if _, err := pool.Exec(ctx, `UPDATE repository_presences SET local_proof = '64769:131' WHERE repository_id = $1`, repoID); err != nil {
		t.Fatalf("store proof: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE repository_presences SET local_proof = '' WHERE repository_id = $1`, repoID); err == nil {
		t.Fatalf("empty proof accepted, want check violation")
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT local_proof FROM repository_presences WHERE repository_id = $1`, repoID).Scan(&proof); err != nil || proof == nil || *proof != "64769:131" {
		t.Fatalf("proof after re-run = %v, err %v", proof, err)
	}
}
