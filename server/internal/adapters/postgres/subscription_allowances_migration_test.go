package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

func TestSubscriptionAllowancesMigration000104(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000104_")); err != nil {
		t.Fatalf("migrate pre-000104: %v", err)
	}

	var userID, accID, ghostID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('allowances-owner', 'Allowances Owner', 'allowances-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
		VALUES ($1, 'openrouter', 'OpenRouter Target', 'subscription', 'free', 'openrouter:target-1')
		RETURNING id
	`, userID).Scan(&accID); err != nil {
		t.Fatalf("seed target tool account: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
		VALUES ($1, 'openrouter', 'OpenRouter Ghost', 'subscription', 'free', 'openrouter:default')
		RETURNING id
	`, userID).Scan(&ghostID); err != nil {
		t.Fatalf("seed ghost tool account: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000104: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000104_subscription_allowances.sql")
	if err != nil {
		t.Fatalf("read 000104: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000104: %v", err)
	}

	for _, bad := range []struct {
		key, kind, payer, origin string
	}{
		{"bad", "tokens", "free", "read"},
		{"bad", "plan", "local", "read"},
		{"bad", "plan", "free", "guessed"},
		{" Upper ", "plan", "free", "read"},
		{" spaced", "plan", "free", "read"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO tool_account_allowances (tool_account_id, quota_key, kind, payer, measure_origin)
			VALUES ($1, $2, $3, $4, $5)
		`, accID, bad.key, bad.kind, bad.payer, bad.origin); err == nil {
			t.Fatalf("invalid allowance (%q, %q, %q, %q) accepted by CHECK constraint", bad.key, bad.kind, bad.payer, bad.origin)
		}
	}

	orch := postgres.NewOrchestrationRepo(pool)
	if err := orch.ReplaceToolAccountAllowances(ctx, accID, []domain.SubscriptionAllowance{{
		QuotaKey: "free", Kind: domain.AllowanceKindPlan, Payer: domain.AllowancePayerFree, MeasureOrigin: domain.AllowanceMeasureOriginRead,
	}}); err == nil {
		t.Fatal("ReplaceToolAccountAllowances outside transaction must fail")
	}

	txMgr := postgres.NewTxManager(pool)
	remTarget, remGhost := 14.5, 99.0
	if err := txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := orch.ReplaceToolAccountAllowances(txCtx, accID, []domain.SubscriptionAllowance{
			{QuotaKey: "free", Kind: domain.AllowanceKindPlan, Payer: domain.AllowancePayerFree, MeasureOrigin: domain.AllowanceMeasureOriginRead},
			{QuotaKey: "credit", Kind: domain.AllowanceKindCredit, Payer: domain.AllowancePayerPaid, MeasureOrigin: domain.AllowanceMeasureOriginDeclared, RemainingAmount: &remTarget, Currency: "USD"},
		}); err != nil {
			return err
		}
		return orch.ReplaceToolAccountAllowances(txCtx, ghostID, []domain.SubscriptionAllowance{
			{QuotaKey: "credit", Kind: domain.AllowanceKindCredit, Payer: domain.AllowancePayerPaid, MeasureOrigin: domain.AllowanceMeasureOriginDeclared, RemainingAmount: &remGhost, Currency: "EUR"},
			{QuotaKey: "extra", Kind: domain.AllowanceKindPlan, Payer: domain.AllowancePayerFree, MeasureOrigin: domain.AllowanceMeasureOriginRead},
		})
	}); err != nil {
		t.Fatalf("ReplaceToolAccountAllowances in tx: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO tool_account_allowances (tool_account_id, quota_key, kind, payer, measure_origin)
		VALUES ($1, 'free', 'plan', 'paid', 'read')
	`, accID); err == nil {
		t.Fatal("duplicate (tool_account_id, quota_key) accepted by UNIQUE constraint")
	}

	if err := txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		_, err := orch.MergeDefaultAccount(txCtx, orchestrationports.MergeDefaultAccountParams{
			OwnerUserID: userID,
			GhostID:     ghostID,
			TargetID:    accID,
			GhostKey:    "openrouter:default",
			Now:         time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
		})
		return err
	}); err != nil {
		t.Fatalf("MergeDefaultAccount: %v", err)
	}

	accs, err := orch.ListToolAccountsByOwner(ctx, userID)
	if err != nil {
		t.Fatalf("ListToolAccountsByOwner: %v", err)
	}
	if len(accs) != 1 || len(accs[0].Allowances) != 3 {
		t.Fatalf("merged allowances = %+v, want 3 (credit kept from target, extra moved from ghost)", accs)
	}
	credit, ok := domain.AllowanceForQuotaKey(accs[0], "credit")
	if !ok || credit.RemainingAmount == nil || *credit.RemainingAmount != 14.5 {
		t.Fatalf("target credit = %+v, want 14.5 (target wins on equal quota_key)", credit)
	}
	if _, ok := domain.AllowanceForQuotaKey(accs[0], "extra"); !ok {
		t.Fatal("distinct ghost quota_key 'extra' was not moved to target")
	}
}
