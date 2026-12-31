package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"strconv"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestCredentialLeaseMigration000145(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000145_")); err != nil {
		t.Fatalf("migrate pre-000145: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	var sessionID int64
	if err := pool.QueryRow(ctx, `
		WITH agent AS (
			INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'opencode', 'worker', 'demo') RETURNING id
		)
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, turn_failure_kind)
		SELECT id, 's0145', 'opencode', 'poll', now(), now(), 'quota' FROM agent RETURNING id
	`, seed.machineID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000145: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000145_credential_lease.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000145: %v", err)
	}
	if kept := rowCount(t, ctx, pool, `SELECT count(*) FROM sessions WHERE id = $1 AND turn_failure_kind = 'quota'`, sessionID); kept != 1 {
		t.Error("the migration lost the kind of a former failure")
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET turn_failure_kind = 'credential' WHERE id = $1`, sessionID); err != nil {
		t.Errorf("credential kind: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET turn_failure_kind = 'banana' WHERE id = $1`, sessionID); err == nil {
		t.Error("a kind outside the list is accepted")
	}
}

func TestLateReportOfAReplacedKeyIsIgnored(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	ring := pgRing(t, "v1", "a1", "")
	ui, orch := postgres.NewUIRepo(pool), postgres.NewOrchestrationRepo(pool)
	accountID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	first, err := ui.StoreToolAccountCredential(ctx, accountID, credentialWrite(t, ring, seed.ownerID, pgSampleKey))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	state := func() domain.CredentialState {
		t.Helper()
		var got domain.CredentialState
		if err := pool.QueryRow(ctx, `SELECT credential_state FROM tool_accounts WHERE id = $1`, accountID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	record := func(fingerprint string, reported domain.CredentialState) {
		t.Helper()
		if err := orch.RecordCredentialState(ctx, accountID, fingerprint, reported); err != nil {
			t.Fatalf("record %s: %v", reported, err)
		}
	}
	record(first.Fingerprint, domain.CredentialStateValid)
	if got := state(); got != domain.CredentialStateValid {
		t.Fatalf("state = %s, want valid", got)
	}
	second, err := ui.StoreToolAccountCredential(ctx, accountID, credentialWrite(t, ring, seed.ownerID, credentialMoved))
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	record(first.Fingerprint, domain.CredentialStateRevokedByProvider)
	record("", domain.CredentialStateRevokedByProvider)
	if got := state(); got != domain.CredentialStateUnverified {
		t.Fatalf("state = %s after a late refusal of the former key", got)
	}
	record(second.Fingerprint, domain.CredentialStateRevokedByProvider)
	if got := state(); got != domain.CredentialStateRevokedByProvider {
		t.Fatalf("state = %s, want refused", got)
	}

	stored, err := orch.FindToolAccountCredential(ctx, seed.ownerID, accountID)
	if err != nil || stored.Fingerprint != second.Fingerprint {
		t.Fatalf("credential = %+v, %v", stored.Fingerprint, err)
	}
	key, err := domain.OpenToolAccountCredential(ring, seed.ownerID, accountID, stored.Envelope)
	if err != nil || key.Reveal() != credentialMoved {
		t.Fatalf("leased key is not the last one: %v", err)
	}
	if _, err := orch.FindToolAccountCredential(ctx, seed.ownerID+1, accountID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("credential of someone else = %v, want not found", err)
	}
	if _, err := ui.RemoveToolAccountCredential(ctx, accountID, credentialWrite(t, ring, seed.ownerID, pgSampleKey)); err != nil {
		t.Fatalf("remove: %v", err)
	}
	record(second.Fingerprint, domain.CredentialStateValid)
	if got := state(); got != domain.CredentialStateAbsent {
		t.Errorf("state = %s after the removal", got)
	}
}

func TestCredentialProbeIsClaimedAndRemembered(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	if _, err := pool.Exec(ctx, `UPDATE installations SET capabilities = $2::jsonb WHERE id = $1`, seed.installationID, takesKeyCaps); err != nil {
		t.Fatal(err)
	}
	ring := pgRing(t, "v1", "a1", "")
	ui, orch := postgres.NewUIRepo(pool), postgres.NewOrchestrationRepo(pool)
	accountID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	if _, err := ui.StoreToolAccountCredential(ctx, accountID, credentialWrite(t, ring, seed.ownerID, pgSampleKey)); err != nil {
		t.Fatalf("store: %v", err)
	}
	if last, err := orch.LastCredentialProbeAt(ctx, accountID); err != nil || last != nil {
		t.Fatalf("last probe = %v, %v, want none", last, err)
	}
	askedAt := time.Date(2026, 12, 30, 9, 5, 0, 0, time.UTC)
	params := []byte(`{"machine_id":` + strconv.FormatInt(seed.machineID, 10) + `,"provider":"anthropic","tool_account_id":` + strconv.FormatInt(accountID, 10) + `}`)
	created, err := orch.CreateAction(ctx, domain.Action{
		Type: apiv3.ActionAccountCredentialProbe, TargetToolAccountID: &accountID, RequesterKind: domain.RequesterKindOperator,
		RequesterHandle: "Odea", Depth: 1, Parameters: params, RequestedAt: askedAt,
	})
	if err != nil {
		t.Fatalf("create probe: %v", err)
	}
	if last, err := orch.LastCredentialProbeAt(ctx, accountID); err != nil || last == nil || !last.Equal(askedAt) {
		t.Fatalf("last probe = %v, %v", last, err)
	}
	if machineID, ownerID, err := orch.GetActionOwnership(ctx, created.ID); err != nil || machineID != seed.machineID || ownerID != seed.ownerID {
		t.Fatalf("ownership = %d, %d, %v", machineID, ownerID, err)
	}
	claimed, err := orch.ClaimPendingActionsForMachine(ctx, seed.machineID, 10)
	if err != nil || len(claimed) != 1 || claimed[0].ID != created.ID || claimed[0].State != domain.ActionStateInProgress {
		t.Fatalf("claimed = %+v, %v", claimed, err)
	}
	write := credentialWrite(t, ring, seed.ownerID, credentialMoved)
	write.DecidedAt = askedAt.Add(time.Minute)
	if _, err := ui.StoreToolAccountCredential(ctx, accountID, write); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if last, err := orch.LastCredentialProbeAt(ctx, accountID); err != nil || last != nil {
		t.Fatalf("last probe of the new key = %v, %v, want none", last, err)
	}

	if err := orch.StoreManagedAccountModels(ctx, seed.installationID, accountID, []byte(`["anthropic/demo"]`), askedAt); err != nil {
		t.Fatalf("store models: %v", err)
	}
	if err := orch.SyncInstallationAccounts(ctx, seed.installationID, nil); err != nil {
		t.Fatalf("declare again: %v", err)
	}
	if kept := rowCount(t, ctx, pool, `SELECT count(*) FROM installation_accounts WHERE tool_account_id = $1 AND models = '["anthropic/demo"]'::jsonb`, accountID); kept != 1 {
		t.Error("the models read on the machine were lost")
	}
	machines, err := orch.ListMachinesLastSeen(ctx, seed.ownerID)
	if err != nil || len(machines) != 1 || machines[0].ID != seed.machineID || machines[0].SeenAt != nil {
		t.Errorf("machines = %+v, %v", machines, err)
	}
}
