package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

func TestToolAccountKeyTermsMigration000152(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000152_")); err != nil {
		t.Fatalf("migrate pre-000152: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	keyID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	ghostID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0022")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000152: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000152_tool_account_key_terms.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000152: %v", err)
	}

	accounts := postgres.NewOrchestrationRepo(pool)
	read := func(id int64) domain.ToolAccount {
		t.Helper()
		listed, err := accounts.ListToolAccountsByOwner(ctx, seed.ownerID)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		byID, err := accounts.GetToolAccountByID(ctx, id)
		if err != nil {
			t.Fatalf("get %d: %v", id, err)
		}
		loaded, err := accounts.LoadOwnerToolAccountData(ctx, seed.ownerID)
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		for _, other := range append(listed, loaded.Accounts...) {
			if other.ID == id && (other.UnusedCredit != byID.UnusedCredit || other.AtZero != byID.AtZero) {
				t.Errorf("loaders disagree on account %d: %+v and %+v", id, other, byID)
			}
		}
		return byID
	}
	if got := read(keyID); got.UnusedCredit != "" || got.AtZero != "" {
		t.Errorf("an existing key states %q and %q, want nothing said", got.UnusedCredit, got.AtZero)
	}

	prefs := postgres.NewUIRepo(pool)
	for _, unused := range apiv3.AllUnusedCredits() {
		for _, atZero := range apiv3.AllAtZeros() {
			terms := domain.KeyTerms{UnusedCredit: unused, AtZero: atZero}
			if err := prefs.SetToolAccountKeyTerms(ctx, ghostID, seed.ownerID, terms); err != nil {
				t.Fatalf("store %+v: %v", terms, err)
			}
			if got := read(ghostID); got.UnusedCredit != unused || got.AtZero != atZero {
				t.Errorf("read %q and %q, want %+v", got.UnusedCredit, got.AtZero, terms)
			}
		}
	}
	if err := prefs.SetToolAccountKeyTerms(ctx, ghostID, seed.ownerID+1, domain.KeyTerms{}); err != nil {
		t.Fatalf("store as another user: %v", err)
	}
	if got := read(ghostID); got.AtZero == "" {
		t.Error("another user erased the owner's choice")
	}
	for name, statement := range map[string]string{
		"unused_credit": `UPDATE tool_accounts SET unused_credit = 'other'`,
		"at_zero":       `UPDATE tool_accounts SET at_zero = 'other'`,
	} {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Errorf("%s accepts a value outside its list", name)
		}
	}

	kept, stated := domain.KeyTerms{UnusedCredit: apiv3.UnusedCreditKept}, read(ghostID)
	if err := prefs.SetToolAccountKeyTerms(ctx, keyID, seed.ownerID, kept); err != nil {
		t.Fatalf("store on the target: %v", err)
	}
	if err := postgres.NewTxManager(pool).WithinTx(ctx, func(ctx context.Context) error {
		_, err := accounts.MergeDefaultAccount(ctx, toolaccountsports.MergeDefaultAccountParams{
			OwnerUserID: seed.ownerID, GhostID: ghostID, GhostKey: "anthropic:api:0022", TargetID: keyID, Now: time.Now().UTC(),
		})
		return err
	}); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got := read(keyID); got.UnusedCredit != kept.UnusedCredit || got.AtZero != stated.AtZero {
		t.Errorf("after the merge: %q and %q, want the target's %q and the merged account's %q",
			got.UnusedCredit, got.AtZero, kept.UnusedCredit, stated.AtZero)
	}
}
