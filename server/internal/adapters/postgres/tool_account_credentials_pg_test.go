package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

const (
	pgSampleKey     = "test-key-0123456789"
	takesKeyCaps    = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`
	credentialMoved = "test-key-9876543210"
)

func credentialWrite(t *testing.T, ring domain.SecretKeyRing, ownerID int64, raw string) uiports.ToolAccountCredentialWrite {
	t.Helper()
	key, ref := domain.NewAPIKey(raw)
	if ref != nil {
		t.Fatal(ref)
	}
	return uiports.ToolAccountCredentialWrite{
		OwnerUserID: ownerID, DecidedAt: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC),
		Seal: func(acc domain.ToolAccount) (domain.SealedToolAccountCredential, error) {
			return domain.SealToolAccountCredential(ring, ownerID, acc.ID, key)
		},
	}
}

func storedKey(t *testing.T, ctx context.Context, pool *pgxpool.Pool, ring domain.SecretKeyRing, ownerID, accountID int64) (string, string) {
	t.Helper()
	var env domain.SecretEnvelope
	if err := pool.QueryRow(ctx, `SELECT ciphertext, nonce, key_id FROM tool_account_credentials WHERE tool_account_id = $1`, accountID).
		Scan(&env.Ciphertext, &env.Nonce, &env.KeyID); err != nil {
		t.Fatalf("read credential of account %d: %v", accountID, err)
	}
	aad, err := domain.ToolAccountCredentialAAD(ownerID, accountID)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := domain.OpenSecret(ring, aad, env)
	if err != nil {
		t.Fatalf("open credential of account %d: %v", accountID, err)
	}
	return string(plain), env.KeyID
}

func managedLinks(t *testing.T, ctx context.Context, pool *pgxpool.Pool, accountID int64) []int64 {
	t.Helper()
	return queryIDs(ctx, t, pool, `
		SELECT installation_id FROM installation_accounts
		WHERE tool_account_id = $1 AND binding_origin = 'odea_managed' ORDER BY installation_id
	`, accountID)
}

func rowCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	return count
}

func TestToolAccountCredentialsMigration000144(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000144_")); err != nil {
		t.Fatalf("migrate pre-000144: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	accountID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET access_mode = 'api_key', credential_custody = 'external_tool', credential_state = 'valid' WHERE id = $1`, accountID); err != nil {
		t.Fatalf("seed access: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000144: %v", err)
	}
	ring := pgRing(t, "v1", "a1", "")
	if _, err := postgres.NewUIRepo(pool).StoreToolAccountCredential(ctx, accountID, credentialWrite(t, ring, seed.ownerID, pgSampleKey)); err != nil {
		t.Fatalf("entrust the key of an account older than the migration: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000144_tool_account_credentials.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000144: %v", err)
	}
	if plain, _ := storedKey(t, ctx, pool, ring, seed.ownerID, accountID); plain != pgSampleKey {
		t.Fatal("the second run lost the key")
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_account_credentials SET nonce = '\x00'::bytea`); err == nil {
		t.Error("a nonce of the wrong size is accepted")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM tool_accounts WHERE id = $1`, accountID); err != nil {
		t.Fatalf("delete account: %v", err)
	}
	if left := rowCount(t, ctx, pool, `SELECT count(*) FROM tool_account_credentials`); left != 0 {
		t.Errorf("%d keys outlive their account", left)
	}
}

func TestManagedCredentialLifecycle(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	if _, err := pool.Exec(ctx, `UPDATE installations SET capabilities = $2::jsonb WHERE id = $1`, seed.installationID, takesKeyCaps); err != nil {
		t.Fatalf("declare accepted access: %v", err)
	}
	ring := pgRing(t, "v1", "a1", "")
	repo, orch := postgres.NewUIRepo(pool), postgres.NewOrchestrationRepo(pool)
	key, ref := domain.NewAPIKey(pgSampleKey)
	if ref != nil {
		t.Fatal(ref)
	}
	acc, ref := domain.NewManagedToolAccount(seed.ownerID, "anthropic", "Work", "00ff", key)
	if ref != nil {
		t.Fatal(ref)
	}
	created, err := repo.CreateManagedToolAccount(ctx, acc, credentialWrite(t, ring, seed.ownerID, pgSampleKey))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	accounts, err := orch.ListToolAccountsByOwner(ctx, seed.ownerID)
	if err != nil || len(accounts) != 1 || !accounts[0].ManualOnly || accounts[0].CredentialState != domain.CredentialStateUnverified {
		t.Fatalf("accounts = %+v, %v", accounts, err)
	}
	if plain, _ := storedKey(t, ctx, pool, ring, seed.ownerID, created.AccountID); plain != pgSampleKey {
		t.Fatal("the stored key is not the one given")
	}
	if links := managedLinks(t, ctx, pool, created.AccountID); !slices.Equal(links, []int64{seed.installationID}) {
		t.Fatalf("links = %v", links)
	}

	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for step, want := range []struct {
		state string
		links int
	}{{"excluded", 0}, {"confirmed", 1}} {
		if err := repo.UpsertInventoryChoice(ctx, seed.machineID, "tool_account", acc.Key, want.state, now.Add(time.Duration(step)*time.Minute), "alice"); err != nil {
			t.Fatalf("machine %s: %v", want.state, err)
		}
		if err := orch.SyncInstallationAccounts(ctx, seed.installationID, nil); err != nil {
			t.Fatalf("declare again: %v", err)
		}
		if links := managedLinks(t, ctx, pool, created.AccountID); len(links) != want.links {
			t.Fatalf("machine %s: links = %v, want %d", want.state, links, want.links)
		}
	}

	replaced, err := repo.StoreToolAccountCredential(ctx, created.AccountID, credentialWrite(t, ring, seed.ownerID, credentialMoved))
	if err != nil || replaced.Fingerprint == created.Fingerprint {
		t.Fatalf("replace = %+v, %v", replaced, err)
	}
	if plain, _ := storedKey(t, ctx, pool, ring, seed.ownerID, created.AccountID); plain != credentialMoved {
		t.Fatal("the former key is still stored")
	}
	for name, write := range map[string]func(uiports.ToolAccountCredentialWrite) error{
		"store": func(write uiports.ToolAccountCredentialWrite) error {
			_, err := repo.StoreToolAccountCredential(ctx, created.AccountID, write)
			return err
		},
		"remove": func(write uiports.ToolAccountCredentialWrite) error {
			_, err := repo.RemoveToolAccountCredential(ctx, created.AccountID, write)
			return err
		},
	} {
		if err := write(credentialWrite(t, ring, seed.ownerID+1, pgSampleKey)); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s by someone else = %v, want not found", name, err)
		}
	}

	if _, err := repo.RemoveToolAccountCredential(ctx, created.AccountID, credentialWrite(t, ring, seed.ownerID, pgSampleKey)); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if left := rowCount(t, ctx, pool, `SELECT count(*) FROM tool_account_credentials`); left != 0 || len(managedLinks(t, ctx, pool, created.AccountID)) != 0 {
		t.Fatalf("after the removal: %d keys, links %v", left, managedLinks(t, ctx, pool, created.AccountID))
	}
	leaked := rowCount(t, ctx, pool, `SELECT count(*) FROM audit_log WHERE details::text LIKE '%test-key-%'`)
	audited := rowCount(t, ctx, pool, `SELECT count(*) FROM audit_log WHERE object_type = 'tool_account' AND object_id = $1`, created.AccountID)
	if leaked != 0 || audited != 3 {
		t.Errorf("audit: %d lines hold the key, %d lines, want 0 and 3", leaked, audited)
	}
}

func TestEntrustedAccountKeepsItsIdentity(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	ring := pgRing(t, "v1", "a1", "")
	repo, orch := postgres.NewUIRepo(pool), postgres.NewOrchestrationRepo(pool)
	declared := domain.ToolAccount{
		OwnerUserID: seed.ownerID, Provider: "anthropic", Label: "Work", Type: domain.AccountTypeAPI, Key: "anthropic:api:0011",
	}
	before, err := orch.UpsertToolAccount(ctx, declared)
	if err != nil {
		t.Fatalf("declare: %v", err)
	}
	link := []domain.InstallationAccount{{ToolAccountID: before.ID}}
	if err := orch.SyncInstallationAccounts(ctx, seed.installationID, link); err != nil {
		t.Fatalf("link: %v", err)
	}
	if err := repo.SetToolAccountChoice(ctx, before.ID, "manual_only", "excluded", time.Now().UTC(), "alice"); err != nil {
		t.Fatalf("switch to Auto: %v", err)
	}

	if _, err := repo.StoreToolAccountCredential(ctx, before.ID, credentialWrite(t, ring, seed.ownerID, pgSampleKey)); err != nil {
		t.Fatalf("entrust: %v", err)
	}
	after, err := orch.UpsertToolAccount(ctx, declared)
	if err != nil || after.ID != before.ID || after.CredentialCustody != domain.CredentialCustodyOdeaManaged {
		t.Fatalf("declared again = %+v, %v", after, err)
	}
	accounts, err := orch.ListToolAccountsByOwner(ctx, seed.ownerID)
	if err != nil || len(accounts) != 1 || accounts[0].ManualOnly {
		t.Fatalf("accounts = %+v, %v, want one still in Auto", accounts, err)
	}
	if err := orch.SyncInstallationAccounts(ctx, seed.installationID, link); err != nil {
		t.Fatalf("declare the link again: %v", err)
	}
	if links := rowCount(t, ctx, pool, `SELECT count(*) FROM installation_accounts WHERE tool_account_id = $1`, before.ID); links != 0 {
		t.Errorf("%d links to a tool that cannot receive the key", links)
	}

	otherID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0022")
	_, err = repo.AttachToolAccountAlias(ctx, uiports.AttachToolAccountParams{
		OwnerUserID: seed.ownerID, SourceAccountID: before.ID, SourceKey: declared.Key, TargetAccountID: otherID, SetAt: time.Now().UTC(), SetByUser: "alice",
	})
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Errorf("attaching an account that holds a key = %v, want a refusal", err)
	}
	if _, err := repo.EndToolAccount(ctx, uiports.EndToolAccountParams{OwnerUserID: seed.ownerID, AccountID: before.ID, EndedAt: time.Now().UTC(), EndedBy: "alice"}); err != nil {
		t.Fatalf("end: %v", err)
	}
	if left := rowCount(t, ctx, pool, `SELECT count(*) FROM tool_account_credentials`); left != 0 {
		t.Errorf("%d keys outlive the end of their subscription", left)
	}
}

func TestReencryptToolAccountCredentials(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	oldRing := pgRing(t, "v1", "a1", "")
	repo := postgres.NewUIRepo(pool)
	var accountIDs []int64
	for _, accountKey := range []string{"anthropic:api:0011", "anthropic:api:0022", "anthropic:api:0033"} {
		accountID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, accountKey)
		if _, err := repo.StoreToolAccountCredential(ctx, accountID, credentialWrite(t, oldRing, seed.ownerID, pgSampleKey)); err != nil {
			t.Fatalf("store: %v", err)
		}
		accountIDs = append(accountIDs, accountID)
	}
	lost := accountIDs[2]
	if _, err := pool.Exec(ctx, `UPDATE tool_account_credentials SET key_id = 'lost' WHERE tool_account_id = $1`, lost); err != nil {
		t.Fatalf("lose a key: %v", err)
	}

	content := postgres.NewContentRepo(pool)
	newRing := pgRing(t, "v2", "b2", "v1:"+strings.Repeat("a1", 32))
	pass := contentapp.NewReencryptor(postgres.NewTxManager(pool), content, newRing).WithCredentialStore(content).WithBatchSize(1)
	for run, want := range []contentapp.ReencryptReport{{Resealed: 2, Unreadable: 1}, {Current: 2, Unreadable: 1}} {
		if report, err := pass.Run(ctx); err != nil || report != want {
			t.Fatalf("run %d = %+v, %v, want %+v", run, report, err, want)
		}
	}
	alone := pgRing(t, "v2", "b2", "")
	for _, accountID := range accountIDs[:2] {
		if plain, keyID := storedKey(t, ctx, pool, alone, seed.ownerID, accountID); plain != pgSampleKey || keyID != "v2" {
			t.Errorf("account %d is under %s", accountID, keyID)
		}
	}
	usage, err := content.GetContentEncryptionUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status := domain.EvaluateContentEncryptionStatus(domain.ContentEncryptionOff, domain.ContentReencryptTargetSecrets,
		domain.ContentKeyLasting, "v2", []string{"v1"}, usage)
	if status.CanRemoveFormerKeys || !slices.Contains(status.UnknownKeyIDs, "lost") {
		t.Errorf("status = %+v, want the unreadable key reported", status)
	}
}
