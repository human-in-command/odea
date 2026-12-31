package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	launchapp "odea/server/internal/app/launch"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testpg"
)

// A refusal that may be another account's leaves no line in the history of an
// account, survives what the connector declares, and gives way to the account's own
// reading. With a single possible account, it is recorded as it always was.
func TestSharedRefusalStaysOutOfTheQuotaHistory(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 123456789, time.UTC)
	for _, tc := range []struct {
		name        string
		accounts    []string
		wantHistory int
	}{
		{"several possible accounts", []string{"sr-a", "sr-b"}, 0},
		{"one possible account", []string{"sr-a"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testpg.NewDatabase(t)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			one := func(query string, args ...any) int64 {
				t.Helper()
				var id int64
				if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
					t.Fatalf("query %q: %v", query, err)
				}
				return id
			}
			userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('sr-owner', 'SR Owner', 'sr@example.test', 'active') RETURNING id`)
			machID := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('sr-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
			var instID int64
			for i, key := range tc.accounts {
				acc := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', $2, 'subscription', $2, 'paid') RETURNING id`, userID, key)
				if i == 0 {
					instID = one(`INSERT INTO installations (machine_id, tool, version, capabilities, parallel_accounts, measured_at)
						VALUES ($1, 'claude-code', '1.0', '{"parallel_accounts":true}'::jsonb, TRUE, $2) RETURNING id`, machID, now)
				}
				if _, err := pool.Exec(ctx, `INSERT INTO installation_accounts (installation_id, tool_account_id, is_default) VALUES ($1, $2, $3)`, instID, acc, i == 0); err != nil {
					t.Fatalf("link account: %v", err)
				}
			}

			clk := ports.NewFakeClock(now)
			orchRepo := postgres.NewOrchestrationRepo(pool).WithClock(clk)
			svc := testorchestration.New(postgres.NewTxManager(pool), orchRepo, postgres.NewMachineRepo(pool), postgres.NewSessionRepo(pool), nil, nil, clk)
			actor := domain.Actor{Kind: domain.ActorMachine, UserID: userID, MachineID: machID, MachineName: "sr-box"}
			full := func() int64 {
				t.Helper()
				return one(`SELECT count(*) FROM quotas WHERE utilization >= 100`)
			}
			history := func() int64 {
				t.Helper()
				return one(`SELECT count(*) FROM quota_history`)
			}

			if _, err := svc.ReportOutOfCredit(ctx, actor, launchapp.OutOfCreditInput{Provider: "anthropic", Window: "5h"}); err != nil {
				t.Fatalf("ReportOutOfCredit: %v", err)
			}
			if got := full(); got != int64(len(tc.accounts)) {
				t.Fatalf("full windows = %d, want one for each possible account", got)
			}
			if got := history(); got != int64(tc.wantHistory) {
				t.Fatalf("history lines = %d, want %d", got, tc.wantHistory)
			}
			if tc.wantHistory > 0 {
				return
			}

			read := func(quotas ...toolaccountsapp.ConnectorToolAccountQuotaInput) {
				t.Helper()
				clk.Advance(time.Minute)
				if _, err := svc.ToolAccounts().PutConnectorToolAccounts(ctx, actor, []toolaccountsapp.ConnectorToolAccountInput{
					{Provider: "anthropic", Label: "sr-a", Identifier: "sr-a", Quotas: quotas},
				}); err != nil {
					t.Fatalf("PutConnectorToolAccounts: %v", err)
				}
			}
			read()
			if marks := one(`SELECT count(*) FROM tool_accounts WHERE capabilities ? 'shared_refusals'`); marks != 2 || full() != 2 {
				t.Fatalf("a declaration without a share: %d marks, %d full windows, want 2 and 2", marks, full())
			}
			used := 30.0
			read(toolaccountsapp.ConnectorToolAccountQuotaInput{Scope: "other", Window: "week", Utilization: &used})
			if left := one(`SELECT count(*) FROM quotas q JOIN tool_accounts ta ON ta.id = q.tool_account_id WHERE q.utilization >= 100 AND ta.key = 'sr-b'`); left != 1 || full() != 1 {
				t.Fatalf("after the reading of one account: %d full windows, %d on the other, want 1 and 1", full(), left)
			}
			// The reading itself is the only line.
			if got := history(); got != 1 {
				t.Fatalf("history lines = %d, want the reading alone", got)
			}
		})
	}
}
