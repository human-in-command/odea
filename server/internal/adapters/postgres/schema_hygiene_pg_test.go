package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
)

// TestSchemaIntegerIDColumnsHaveForeignKeys checks integer *_id FKs (#2917).
func TestSchemaIntegerIDColumnsHaveForeignKeys(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	allowlist := map[string]string{
		"agent_feedback.owner_user_id":        "telemetry",
		"agent_feedback.session_id":           "telemetry",
		"agent_feedback.thread_id":            "telemetry",
		"arbitration_audit_log.owner_user_id": "audit/telemetry",
		"audit_log.object_id":                 "polymorphic audit",
		"audit_log.details_organization_id":   "journal outlives the organization",
		"audit_log.details_team_id":           "journal outlives the team",
		"command_usage.agent_id":              "telemetry (0 sentinel)",
		"conduct_events.thread_id":            "telemetry",
		"deck_favorites.section_id":           "0 sentinel for panels above first section (blocks.id when > 0)",
		"deck_reads.max_block_id":             "high-water cursor",
		"deck_reads.max_remark_id":            "high-water cursor",
		"deck_reads.max_version_id":           "high-water cursor",
		"reconnect_streams.card_id":           "dead column kept until 2.0",
		"threads.last_message_id":             "circular cache",
		"write_refusals.thread_id":            "telemetry",
	}

	rows, err := pool.Query(ctx, `
		SELECT c.relname, a.attname
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relkind = 'r'
		  AND c.relpersistence <> 'u'
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		  AND a.attname LIKE '%\_id' ESCAPE '\'
		  AND a.atttypid IN ('int2'::regtype, 'int4'::regtype, 'int8'::regtype)
		  AND NOT EXISTS (
			  SELECT 1
			  FROM pg_constraint con
			  WHERE con.conrelid = c.oid
			    AND con.contype = 'f'
			    AND a.attnum = ANY(con.conkey)
		  )
		ORDER BY c.relname, a.attname
	`)
	if err != nil {
		t.Fatalf("query integer *_id columns without FK: %v", err)
	}
	defer rows.Close()

	seen := make(map[string]bool, len(allowlist))
	var missing []string
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatalf("scan row: %v", err)
		}
		key := table + "." + col
		if _, ok := allowlist[key]; ok {
			seen[key] = true
			continue
		}
		missing = append(missing, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate rows: %v", err)
	}
	if len(seen) == 0 {
		t.Fatal("no allowlisted *_id columns found; schema query may be empty")
	}
	for key := range allowlist {
		if !seen[key] {
			t.Errorf("dead allowlist entry %q: column not found without FK", key)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("integer *_id columns missing foreign key (and not allowlisted): %v", missing)
	}
}

// TestSchemaNoRedundantLeftPrefixBtreeIndexes checks left-prefix btree indexes (#2917).
func TestSchemaNoRedundantLeftPrefixBtreeIndexes(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var checked int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_index i
		JOIN pg_class ic ON ic.oid = i.indexrelid
		JOIN pg_class tc ON tc.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = tc.relnamespace
		JOIN pg_am am ON am.oid = ic.relam
		WHERE n.nspname = 'public'
		  AND tc.relkind = 'r'
		  AND i.indisvalid
		  AND i.indpred IS NULL
		  AND i.indexprs IS NULL
		  AND am.amname = 'btree'
	`).Scan(&checked); err != nil {
		t.Fatalf("count btree indexes: %v", err)
	}
	if checked == 0 {
		t.Fatal("expected > 0 btree indexes in migrated schema")
	}

	rows, err := pool.Query(ctx, `
		WITH idx AS (
			SELECT
				i.indexrelid,
				ic.relname AS index_name,
				i.indrelid,
				tc.relname AS table_name,
				i.indisprimary,
				i.indisunique,
				i.indpred IS NOT NULL AS has_pred,
				i.indexprs IS NOT NULL AS has_expr,
				am.amname,
				(string_to_array(i.indkey::text, ' ')::int2[])[1:i.indnkeyatts] AS cols
			FROM pg_index i
			JOIN pg_class ic ON ic.oid = i.indexrelid
			JOIN pg_class tc ON tc.oid = i.indrelid
			JOIN pg_namespace n ON n.oid = tc.relnamespace
			JOIN pg_am am ON am.oid = ic.relam
			WHERE n.nspname = 'public'
			  AND tc.relkind = 'r'
			  AND i.indisvalid
		)
		SELECT a.table_name, a.index_name, b.index_name
		FROM idx a
		JOIN idx b ON b.indrelid = a.indrelid AND b.indexrelid <> a.indexrelid
		WHERE NOT a.indisprimary
		  AND NOT a.indisunique
		  AND NOT a.has_pred
		  AND NOT a.has_expr
		  AND a.amname = 'btree'
		  AND (b.indisprimary OR b.indisunique)
		  AND NOT b.has_pred
		  AND NOT b.has_expr
		  AND b.amname = 'btree'
		  AND array_length(a.cols, 1) <= array_length(b.cols, 1)
		  AND b.cols[1:array_length(a.cols, 1)] = a.cols
		ORDER BY a.table_name, a.index_name, b.index_name
	`)
	if err != nil {
		t.Fatalf("query redundant left-prefix btree indexes: %v", err)
	}
	defer rows.Close()

	var redundant []string
	for rows.Next() {
		var table, idxName, coveringName string
		if err := rows.Scan(&table, &idxName, &coveringName); err != nil {
			t.Fatalf("scan row: %v", err)
		}
		redundant = append(redundant, fmt.Sprintf("%s.%s (covered by %s)", table, idxName, coveringName))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate rows: %v", err)
	}
	if len(redundant) > 0 {
		t.Fatalf("redundant unpredicated left-prefix btree indexes found: %v", redundant)
	}
}
