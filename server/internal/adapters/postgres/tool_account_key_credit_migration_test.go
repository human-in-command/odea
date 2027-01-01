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

func TestToolAccountKeyCreditMigration000161(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000161_")); err != nil {
		t.Fatalf("migrate pre-000161: %v", err)
	}
	seed := seedAccessOwner(t, ctx, pool)
	keyID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	ghostID := seedAccount(t, ctx, pool, seed.ownerID, "anthropic", domain.AccountTypeAPI, "anthropic:api:0022")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000161: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000161_tool_account_key_credit.sql")
	if err != nil {
		t.Fatalf("read 000161: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000161: %v", err)
	}

	accounts := postgres.NewOrchestrationRepo(pool)
	read := func(id int64) domain.ToolAccount {
		t.Helper()
		byID, err := accounts.GetToolAccountByID(ctx, id)
		if err != nil {
			t.Fatalf("get %d: %v", id, err)
		}
		listed, err := accounts.ListToolAccountsByOwner(ctx, seed.ownerID)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		loaded, err := accounts.LoadOwnerToolAccountData(ctx, seed.ownerID)
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		for _, other := range append(listed, loaded.Accounts...) {
			if other.ID == id && (other.CreditPerMonthUSD != byID.CreditPerMonthUSD || other.CreditRenewsOn != byID.CreditRenewsOn) {
				t.Errorf("loaders disagree on account %d: %+v and %+v", id, other, byID)
			}
		}
		return byID
	}
	if got := read(keyID); got.CreditPerMonthUSD != 0 || got.CreditRenewsOn != "" {
		t.Errorf("an existing key states %v and %q", got.CreditPerMonthUSD, got.CreditRenewsOn)
	}

	prefs := postgres.NewUIRepo(pool)
	store := func(id, owner int64, terms domain.KeyTerms) {
		t.Helper()
		if err := prefs.SetToolAccountKeyTerms(ctx, id, owner, terms); err != nil {
			t.Fatalf("store %+v: %v", terms, err)
		}
	}
	amount, date, none, empty := 100.0, "2027-01-31", 0.0, ""
	stated := domain.KeyTerms{UnusedCredit: apiv3.UnusedCreditLost, CreditPerMonthUSD: &amount, CreditRenewsOn: &date}
	store(ghostID, seed.ownerID, stated)
	store(ghostID, seed.ownerID, domain.KeyTerms{UnusedCredit: apiv3.UnusedCreditLost})
	store(ghostID, seed.ownerID+1, domain.KeyTerms{CreditPerMonthUSD: &none, CreditRenewsOn: &empty})
	if got := read(ghostID); got.CreditPerMonthUSD != amount || got.CreditRenewsOn != date {
		t.Errorf("read %v and %q, want %v and %q", got.CreditPerMonthUSD, got.CreditRenewsOn, amount, date)
	}
	if err := postgres.NewTxManager(pool).WithinTx(ctx, func(ctx context.Context) error {
		_, err := accounts.MergeDefaultAccount(ctx, toolaccountsports.MergeDefaultAccountParams{
			OwnerUserID: seed.ownerID, GhostID: ghostID, GhostKey: "anthropic:api:0022", TargetID: keyID, Now: time.Now().UTC(),
		})
		return err
	}); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got := read(keyID); got.CreditPerMonthUSD != amount || got.CreditRenewsOn != date {
		t.Errorf("after the merge: %v and %q", got.CreditPerMonthUSD, got.CreditRenewsOn)
	}
	store(keyID, seed.ownerID, domain.KeyTerms{CreditPerMonthUSD: &none, CreditRenewsOn: &empty})
	if got := read(keyID); got.CreditPerMonthUSD != 0 || got.CreditRenewsOn != "" {
		t.Errorf("erased facts read %v and %q", got.CreditPerMonthUSD, got.CreditRenewsOn)
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET credit_per_month_usd = -1 WHERE id = $1`, keyID); err == nil {
		t.Error("a negative amount is accepted")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, change, value_before, value_asked, expires_at)
		VALUES ($1, $2, 'credit_renews_on', 'none', '2027-01-31', $3)
	`, seed.ownerID, keyID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("a card asking for a renewal date: %v", err)
	}
}
