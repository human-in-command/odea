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
)

type accessSeed struct{ ownerID, machineID, installationID int64 }

func seedAccessOwner(t *testing.T, ctx context.Context, pool *pgxpool.Pool) accessSeed {
	t.Helper()
	var seed accessSeed
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id
	`).Scan(&seed.ownerID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'devbox', 'machine') RETURNING id
	`, seed.ownerID).Scan(&seed.machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool, version, capabilities, measured_at)
		VALUES ($1, 'opencode', '1.0.0', '{}'::jsonb, NOW()) RETURNING id
	`, seed.machineID).Scan(&seed.installationID); err != nil {
		t.Fatalf("seed installation: %v", err)
	}
	return seed
}

func seedAccount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ownerID int64, provider, accType, key string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
		VALUES ($1, $2, $4, $3, CASE WHEN $3 = 'local' THEN 'local' ELSE 'paid' END, $4) RETURNING id
	`, ownerID, provider, accType, key).Scan(&id); err != nil {
		t.Fatalf("seed account %s: %v", key, err)
	}
	return id
}

func TestSubscriptionAccessMigration000138(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000138_")); err != nil {
		t.Fatalf("migrate pre-000138: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	accounts := []domain.ToolAccount{
		{Provider: "anthropic", Type: domain.AccountTypeSubscription, Key: "anthropic:org:acc"},
		{Provider: "anthropic", Type: domain.AccountTypeAPI, Key: "anthropic:api:0011"},
		{Provider: "xai", Type: domain.AccountTypeSubscription, Key: "xai:key:0011"},
		{Provider: "openrouter", Type: domain.AccountTypeSubscription, Key: "openrouter:default"},
		{Provider: "opencode", Type: domain.AccountTypeSubscription, Key: "opencode:default"},
		{Provider: "kilo", Type: domain.AccountTypeSubscription, Key: "kilo:free"},
		{Provider: "requesty", Type: domain.AccountTypeSubscription, Key: "requesty:default"},
		{Provider: "local", Type: domain.AccountTypeLocal, Key: "local:1"},
	}
	for index := range accounts {
		acc := &accounts[index]
		acc.ID = seedAccount(t, ctx, pool, seed.ownerID, acc.Provider, acc.Type, acc.Key)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO installation_accounts (installation_id, tool_account_id) VALUES ($1, $2)
	`, seed.installationID, accounts[1].ID); err != nil {
		t.Fatalf("seed link: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000138: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET credential_state = 'valid' WHERE id = $1`, accounts[1].ID); err != nil {
		t.Fatalf("mark a credential valid: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000138_subscription_access_model.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000138: %v", err)
	}

	for index, acc := range accounts {
		var got domain.ToolAccount
		if err := pool.QueryRow(ctx, `
			SELECT type, access_mode, credential_custody, credential_state FROM tool_accounts WHERE id = $1
		`, acc.ID).Scan(&got.Type, &got.AccessMode, &got.CredentialCustody, &got.CredentialState); err != nil {
			t.Fatalf("read %s: %v", acc.Key, err)
		}
		want := domain.WithSubscriptionAccess(acc)
		if index == 1 {
			want.CredentialState = domain.CredentialStateValid
		}
		if got.Type != acc.Type || got.AccessMode != want.AccessMode ||
			got.CredentialCustody != want.CredentialCustody || got.CredentialState != want.CredentialState {
			t.Errorf("%s = %+v, want what the domain derives: %+v", acc.Key, got, want)
		}
	}
	var origin string
	if err := pool.QueryRow(ctx, `SELECT binding_origin FROM installation_accounts WHERE tool_account_id = $1`, accounts[1].ID).Scan(&origin); err != nil || origin != "connector" {
		t.Errorf("binding_origin = %q, %v, want connector", origin, err)
	}
	for name, statement := range map[string]string{
		"access_mode":      `UPDATE tool_accounts SET access_mode = 'other'`,
		"custody":          `UPDATE tool_accounts SET credential_custody = 'other'`,
		"credential_state": `UPDATE tool_accounts SET credential_state = 'other'`,
		"binding_origin":   `UPDATE installation_accounts SET binding_origin = 'other'`,
	} {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Errorf("%s accepts a value outside its list", name)
		}
	}
}

func TestMachineAccountAccessIsKeptPerMachine(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	accountID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	repo := postgres.NewOrchestrationRepo(pool)

	if none, err := repo.FindMachineAccountAccess(ctx, seed.machineID, accountID); err != nil || none != nil {
		t.Fatalf("before any report = %+v, %v", none, err)
	}
	checkedAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for _, reason := range domain.AllAccessReasonCodes() {
		for _, source := range domain.AllAccessSources() {
			if err := repo.UpsertMachineAccountAccess(ctx, domain.MachineAccountAccess{
				MachineID: seed.machineID, ToolAccountID: accountID, State: domain.AccessStateRefused,
				ReasonCode: reason, Source: source, CheckedAt: checkedAt,
			}); err != nil {
				t.Fatalf("store %s from %s: %v", reason, source, err)
			}
		}
	}
	for _, state := range domain.AllAccessStates() {
		if err := repo.UpsertMachineAccountAccess(ctx, domain.MachineAccountAccess{
			MachineID: seed.machineID, ToolAccountID: accountID, State: state, CheckedAt: checkedAt,
		}); err != nil {
			t.Fatalf("store %s: %v", state, err)
		}
		got, err := repo.FindMachineAccountAccess(ctx, seed.machineID, accountID)
		if err != nil || got == nil || got.State != state || got.ReasonCode != "" || !got.CheckedAt.Equal(checkedAt) {
			t.Fatalf("read %s = %+v, %v", state, got, err)
		}
	}
}

func TestSyncInstallationAccountsKeepsWhatOdeaLinked(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	managedID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	declaredID := seedAccount(t, ctx, pool, seed.ownerID, "openrouter", domain.AccountTypeSubscription, "openrouter:key:0011")
	repo := postgres.NewOrchestrationRepo(pool)
	if err := repo.UpsertInstallationAccount(ctx, domain.InstallationAccount{
		InstallationID: seed.installationID, ToolAccountID: managedID, BindingOrigin: domain.BindingOriginOdeaManaged,
	}); err != nil {
		t.Fatalf("link the managed account: %v", err)
	}

	declared := []domain.InstallationAccount{{
		InstallationID: seed.installationID, ToolAccountID: declaredID, Models: []byte(`["openrouter/openrouter/free"]`),
	}}
	for _, step := range []struct {
		name     string
		accounts []domain.InstallationAccount
		links    int
	}{
		{"the connector declares another account", declared, 2},
		{"the connector declares none", nil, 1},
	} {
		if err := repo.SyncInstallationAccounts(ctx, seed.installationID, step.accounts); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		links, err := repo.ListInstallationAccountsByInstallationIDs(ctx, []int64{seed.installationID})
		if err != nil || len(links[seed.installationID]) != step.links {
			t.Fatalf("%s: links = %+v, %v, want %d", step.name, links, err, step.links)
		}
		for _, link := range links[seed.installationID] {
			if link.ToolAccountID != managedID {
				continue
			}
			if link.BindingOrigin != domain.BindingOriginOdeaManaged {
				t.Errorf("%s: origin = %s", step.name, link.BindingOrigin)
			}
			if len(domain.ExtractDeclaredModelIDsFromArray(link.Models)) == 0 {
				t.Errorf("%s: no model from the server catalog", step.name)
			}
		}
	}
}
