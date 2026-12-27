package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestSubscriptionAllowancesMigration000104(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000104_")); err != nil {
		t.Fatalf("migrate pre-000104: %v", err)
	}

	var userID, accID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('allowances-owner', 'Allowances Owner', 'allowances-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
		VALUES ($1, 'openrouter', 'OpenRouter Dual', 'subscription', 'free', 'openrouter:dual-1')
		RETURNING id
	`, userID).Scan(&accID); err != nil {
		t.Fatalf("seed tool account: %v", err)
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
		kind, payer, origin string
	}{
		{"tokens", "free", "read"},
		{"plan", "local", "read"},
		{"plan", "free", "guessed"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO tool_account_allowances (tool_account_id, kind, payer, measure_origin)
			VALUES ($1, $2, $3, $4)
		`, accID, bad.kind, bad.payer, bad.origin); err == nil {
			t.Fatalf("invalid allowance (%q, %q, %q) accepted by CHECK constraint", bad.kind, bad.payer, bad.origin)
		}
	}

	orch := postgres.NewOrchestrationRepo(pool)
	used := 25.0
	unit := domain.AllowancePlanUnitPercent
	rem := 14.5
	if err := orch.ReplaceToolAccountAllowances(ctx, accID, []domain.SubscriptionAllowance{
		{
			Kind:          domain.AllowanceKindPlan,
			Payer:         domain.AllowancePayerFree,
			MeasureOrigin: domain.AllowanceMeasureOriginRead,
			UsedShare:     &used,
			UsedUnit:      &unit,
		},
		{
			Kind:            domain.AllowanceKindCredit,
			Payer:           domain.AllowancePayerPaid,
			MeasureOrigin:   domain.AllowanceMeasureOriginDeclared,
			RemainingAmount: &rem,
			Currency:        "USD",
		},
	}); err != nil {
		t.Fatalf("ReplaceToolAccountAllowances: %v", err)
	}

	accs, err := orch.ListToolAccountsByOwner(ctx, userID)
	if err != nil {
		t.Fatalf("ListToolAccountsByOwner: %v", err)
	}
	if len(accs) != 1 || len(accs[0].Allowances) != 2 {
		t.Fatalf("ListToolAccountsByOwner allowances = %+v, want 2 allowances", accs)
	}
}
