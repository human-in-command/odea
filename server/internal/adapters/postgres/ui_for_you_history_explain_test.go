package postgres_test

import (
	"context"
	"odea/server/internal/domain"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestForYouHistoryEntriesExplainUsesActionsIndexPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var userID, machID, instID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('expl', 'Expl', 'expl@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'expl-box', 'machine') RETURNING id`, userID).Scan(&machID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO installations (machine_id, tool) VALUES ($1, 'codex') RETURNING id`, machID).Scan(&instID); err != nil {
		t.Fatalf("seed installation: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO actions (type, target_installation_id, requester_kind, requester_handle, depth, state, parameters)
		VALUES ($1, $2, 'operator', 'expl@odea', 1, 'done', '{"tool":"codex"}')`, apiv3.ActionLaunchConsentGive, instID); err != nil {
		t.Fatalf("seed action: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatalf("set enable_seqscan: %v", err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN `+postgres.ForYouHistoryEntriesQueryForExplain(), userID, false, 100, apiv3.ActionLaunchConsentGive, domain.HumanAddressSuffix)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan.WriteString(line + "\n")
	}
	rows.Close()
	t.Logf("ForYouHistoryEntriesQuery 8-branch plan:\n%s", plan.String())
	if !strings.Contains(plan.String(), "ix_actions_launch_consent_lookup") {
		t.Fatalf("plan does not use ix_actions_launch_consent_lookup:\n%s", plan.String())
	}
}
