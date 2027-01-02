package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func VerifyConfiguredKeysOpenStoredContent(
	ctx context.Context,
	pool *pgxpool.Pool,
	keyState domain.ContentKeyState,
	ring domain.SecretKeyRing,
	logger *slog.Logger,
) error {
	if pool == nil {
		return nil
	}
	samples, err := queryEncryptedContentSamples(ctx, pool)
	if err != nil {
		return err
	}
	if err := domain.ValidateConfiguredKeysForSamples(keyState, ring, samples); err != nil {
		return err
	}
	if len(samples) == 0 {
		return nil
	}
	var keyOrder []string
	tablesByKey := make(map[string][]string, len(samples))
	for _, sample := range samples {
		if _, seen := tablesByKey[sample.KeyID]; !seen {
			keyOrder = append(keyOrder, sample.KeyID)
		}
		tablesByKey[sample.KeyID] = append(tablesByKey[sample.KeyID], sample.Table)
	}
	for _, keyID := range keyOrder {
		if err := verifyKeyOpensAnySampledTable(ctx, pool, keyID, tablesByKey[keyID], ring, logger); err != nil {
			return err
		}
	}
	return nil
}

type failedStartupProbe struct {
	table string
	err   error
}

func verifyKeyOpensAnySampledTable(
	ctx context.Context,
	querier Querier,
	keyID string,
	tables []string,
	ring domain.SecretKeyRing,
	logger *slog.Logger,
) error {
	var failed []failedStartupProbe
	for _, table := range tables {
		res, err := probeEncryptedTableRow(ctx, querier, table, keyID, ring)
		if err != nil {
			return err
		}
		if res.opened {
			if logger != nil {
				for _, f := range failed {
					logger.Warn("encrypted content probe failed before another table opened with the configured key",
						slog.String("table", f.table),
						slog.String("content_key_id", keyID),
					)
				}
			}
			return nil
		}
		failed = append(failed, failedStartupProbe{table: table, err: res.openErr})
	}
	first := failed[0]
	cause := first.err
	if cause == nil {
		cause = errors.New("no readable encrypted row found")
	}
	return domain.ContentKeyOpenFailureError(first.table, keyID, cause)
}

func encryptedContentSamplesQuerySQL() string {
	parts := make([]string, 0, len(contentUsageTableSpecs))
	for _, spec := range contentUsageTableSpecs {
		where := "content_key_id IS NOT NULL"
		if spec.hasContentSQL != "" {
			where += " AND (" + spec.hasContentSQL + ")"
		}
		parts = append(parts, fmt.Sprintf(
			"SELECT '%s'::text AS table_name, content_key_id FROM %s WHERE %s GROUP BY content_key_id",
			spec.table, spec.table, where,
		))
	}
	return strings.Join(parts, "\nUNION ALL\n")
}

func queryEncryptedContentSamples(ctx context.Context, querier Querier) ([]domain.ContentKeySample, error) {
	rows, err := querier.Query(ctx, encryptedContentSamplesQuerySQL())
	if err != nil {
		return nil, fmt.Errorf("sample encrypted content keys: %w", err)
	}
	defer rows.Close()

	var samples []domain.ContentKeySample
	for rows.Next() {
		var sample domain.ContentKeySample
		if scanErr := rows.Scan(&sample.Table, &sample.KeyID); scanErr != nil {
			return nil, fmt.Errorf("scan encrypted content sample: %w", scanErr)
		}
		samples = append(samples, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate encrypted content samples: %w", err)
	}
	return samples, nil
}

type contentProbeColumn struct {
	column       string
	isJSONB      bool
	hasClearKeys bool
}

type contentProbeSpec struct {
	fromSQL     string
	alias       string
	scopeKind   domain.ContentScopeKind
	scopeIDExpr string
	cols        []contentProbeColumn
}

func threadProbeSpec(table string, cols ...string) contentProbeSpec {
	probeCols := make([]contentProbeColumn, len(cols))
	for i, c := range cols {
		probeCols[i] = contentProbeColumn{column: c}
	}
	return contentProbeSpec{
		fromSQL:     table,
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "thread_id",
		cols:        probeCols,
	}
}

var contentProbeSpecs = map[string]contentProbeSpec{
	"crew_agreements":          ownerTextProbeSpec(crewAgreementTexts),
	"crews":                    ownerTextProbeSpec(crewTexts),
	"structure_change_answers": ownerTextProbeSpec(structureAnswerTexts),
	"structure_changes":        ownerTextProbeSpec(structureChangeTexts),
	"structure_versions":       ownerTextProbeSpec(structureVersionTexts),
	"project_command_sets": {
		fromSQL:     "project_command_sets",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: "owner_user_id",
		cols:        []contentProbeColumn{{column: "commands"}},
	},
	"session_termination_requests": {
		fromSQL:     "session_termination_requests",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: "owner_user_id",
		cols:        []contentProbeColumn{{column: "reason"}},
	},
	"actions": {
		fromSQL:     "actions a",
		alias:       "a.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: actionOwnerUserIDSQL("a"),
		cols:        []contentProbeColumn{{column: "parameters", isJSONB: true, hasClearKeys: true}, {column: "result", isJSONB: true, hasClearKeys: true}},
	},
	"agent_feedback": {
		fromSQL:     "agent_feedback af",
		alias:       "af.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: feedbackOwnerUserIDSQL("af"),
		cols:        []contentProbeColumn{{column: "title"}},
	},
	"attachments":     threadProbeSpec("attachments", "name"),
	"block_proposals": threadProbeSpec("block_proposals", "content", "caption", "reason", "decision_reason"),
	"block_remarks":   threadProbeSpec("block_remarks", "body"),
	"block_versions": {
		fromSQL:     "block_versions bv JOIN blocks b ON b.id = bv.block_id",
		alias:       "bv.",
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "b.thread_id",
		cols:        []contentProbeColumn{{column: "content"}, {column: "caption"}},
	},
	"blocks": {
		fromSQL:     "blocks",
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "thread_id",
		cols:        []contentProbeColumn{{column: "content"}, {column: "caption"}, {column: "choices", isJSONB: true}},
	},
	"breadcrumbs": threadProbeSpec("breadcrumbs", "line"),
	"decisions":   threadProbeSpec("decisions", "text"),
	"deck_rounds": {
		fromSQL:     "deck_rounds dr JOIN decks d ON d.id = dr.deck_id",
		alias:       "dr.",
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "d.thread_id",
		cols:        []contentProbeColumn{{column: "title"}, {column: "question"}, {column: "panels", isJSONB: true}},
	},
	"decks":             threadProbeSpec("decks", "title"),
	"documents":         threadProbeSpec("documents", "title"),
	"entry_requests":    threadProbeSpec("entry_requests", "reason"),
	"gateway_proposals": threadProbeSpec("gateway_proposals", "reason"),
	"handoffs": {
		fromSQL:     "handoffs h",
		alias:       "h.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: handoffOwnerUserIDSQL("h"),
		cols:        []contentProbeColumn{{column: "handoff_note"}, {column: "reason"}, {column: "parameters", isJSONB: true, hasClearKeys: true}},
	},
	"launch_refusals":       ownerTextProbeSpec(launchRefusalTexts),
	"mandate_transfers":     threadProbeSpec("mandate_transfers", "line"),
	"messages":              threadProbeSpec("messages", "content"),
	"pending_agent_invites": threadProbeSpec("pending_agent_invites", "reason"),
	"permission_requests": {
		fromSQL:     "permission_requests pr",
		alias:       "pr.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: permissionRequestOwnerUserIDSQL("pr"),
		cols:        []contentProbeColumn{{column: "input", isJSONB: true}, {column: "options", isJSONB: true}, {column: "reason"}},
	},
	"presets": {
		fromSQL:     "presets",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: "owner_user_id",
		cols:        []contentProbeColumn{{column: "title"}},
	},
	"request_statuses": {
		fromSQL:     "request_statuses rs JOIN messages m ON m.id = rs.message_id",
		alias:       "rs.",
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "m.thread_id",
		cols:        []contentProbeColumn{{column: "result"}, {column: "answer_text"}},
	},
	"secrets": threadProbeSpec("secrets", "note"),
	"served_welcomes": {
		fromSQL:     "served_welcomes sw",
		alias:       "sw.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: sessionOwnerUserIDSQL("sw.session_id"),
		cols:        []contentProbeColumn{{column: "body"}},
	},
	"sessions": {
		fromSQL:     "sessions sess",
		alias:       "sess.",
		scopeKind:   domain.ContentScopeOwner,
		scopeIDExpr: sessionOwnerUserIDSQL("sess.id"),
		cols:        []contentProbeColumn{{column: "task_contract", isJSONB: true}},
	},
	"thread_pins":  threadProbeSpec("thread_pins", "note"),
	"thread_steps": threadProbeSpec("thread_steps", "body"),
	"threads": {
		fromSQL:     "threads",
		scopeKind:   domain.ContentScopeThread,
		scopeIDExpr: "id",
		cols:        []contentProbeColumn{{column: "subject"}},
	},
	"wakeups": threadProbeSpec("wakeups", "body"),
}

const maxStartupProbeRowsPerTable = 20

type probeResult struct {
	opened  bool
	openErr error
}

func probeEncryptedTableRow(
	ctx context.Context,
	querier Querier,
	table string,
	keyID string,
	ring domain.SecretKeyRing,
) (probeResult, error) {
	switch table {
	case "agent_feedback":
		return probeAgentFeedbackRow(ctx, querier, keyID, ring)
	case "breadcrumbs":
		return probeBreadcrumbRow(ctx, querier, keyID, ring)
	}
	spec, ok := contentProbeSpecs[table]
	if !ok {
		return probeResult{}, fmt.Errorf("missing startup probe spec for %q", table)
	}
	var lastOpenErr error
	for _, col := range spec.cols {
		res, err := probeTableColumnRows(ctx, querier, table, spec, col, keyID, ring)
		if err != nil {
			return probeResult{}, err
		}
		if res.opened {
			return res, nil
		}
		if res.openErr != nil {
			lastOpenErr = res.openErr
		}
	}
	return probeResult{openErr: lastOpenErr}, nil
}

func openProbedJSON(ring domain.SecretKeyRing, scope domain.ContentScope, keyID string, hasClearKeys bool, raw []byte) error {
	if hasClearKeys {
		_, err := domain.ReadStoredContentJSONWithClearKeys(ring, scope, &keyID, raw)
		return err
	}
	_, err := domain.OpenContentJSON(ring, scope, keyID, raw)
	return err
}

func probeTableColumnRows(
	ctx context.Context,
	querier Querier,
	table string,
	spec contentProbeSpec,
	col contentProbeColumn,
	keyID string,
	ring domain.SecretKeyRing,
) (probeResult, error) {
	colExpr := spec.alias + col.column
	query := fmt.Sprintf(
		"SELECT %s, %s FROM %s WHERE %scontent_key_id = $1 AND %s IS NOT NULL LIMIT %d",
		spec.scopeIDExpr, colExpr, spec.fromSQL, spec.alias, colExpr, maxStartupProbeRowsPerTable,
	)
	rows, err := querier.Query(ctx, query, keyID)
	if err != nil {
		return probeResult{}, fmt.Errorf("probe %s.%s: %w", table, col.column, err)
	}
	defer rows.Close()

	var lastOpenErr error
	for rows.Next() {
		var scopeID *int64
		if col.isJSONB {
			var raw []byte
			if scanErr := rows.Scan(&scopeID, &raw); scanErr != nil {
				return probeResult{}, fmt.Errorf("scan %s.%s: %w", table, col.column, scanErr)
			}
			if scopeID == nil || *scopeID <= 0 {
				lastOpenErr = fmt.Errorf("missing scope for %s.%s", table, col.column)
				continue
			}
			scope := domain.ContentScope{Table: table, Column: col.column, ScopeKind: spec.scopeKind, ScopeID: *scopeID}
			if openErr := openProbedJSON(ring, scope, keyID, col.hasClearKeys, raw); openErr != nil {
				lastOpenErr = openErr
				continue
			}
			return probeResult{opened: true}, nil
		}
		var sealed string
		if scanErr := rows.Scan(&scopeID, &sealed); scanErr != nil {
			return probeResult{}, fmt.Errorf("scan %s.%s: %w", table, col.column, scanErr)
		}
		if scopeID == nil || *scopeID <= 0 {
			lastOpenErr = fmt.Errorf("missing scope for %s.%s", table, col.column)
			continue
		}
		scope := domain.ContentScope{Table: table, Column: col.column, ScopeKind: spec.scopeKind, ScopeID: *scopeID}
		if _, openErr := domain.OpenContent(ring, scope, keyID, sealed); openErr != nil {
			lastOpenErr = openErr
			continue
		}
		return probeResult{opened: true}, nil
	}
	if err := rows.Err(); err != nil {
		return probeResult{}, fmt.Errorf("iterate %s.%s: %w", table, col.column, err)
	}
	return probeResult{openErr: lastOpenErr}, nil
}

func probeAgentFeedbackRow(ctx context.Context, querier Querier, keyID string, ring domain.SecretKeyRing) (probeResult, error) {
	rows, err := querier.Query(ctx, fmt.Sprintf(`
		SELECT %s, af.thread_id, af.title
		FROM agent_feedback af
		WHERE af.content_key_id = $1
		LIMIT %d
	`, feedbackOwnerUserIDSQL("af"), maxStartupProbeRowsPerTable), keyID)
	if err != nil {
		return probeResult{}, fmt.Errorf("probe agent_feedback.title: %w", err)
	}
	defer rows.Close()

	var lastOpenErr error
	for rows.Next() {
		var ownerUserID *int64
		var threadID *int64
		var title string
		if scanErr := rows.Scan(&ownerUserID, &threadID, &title); scanErr != nil {
			return probeResult{}, fmt.Errorf("scan agent_feedback.title: %w", scanErr)
		}
		var ownerID int64
		if ownerUserID != nil {
			ownerID = *ownerUserID
		}
		scope, scopeErr := feedbackContentScope(ownerID, threadID, "title")
		if scopeErr != nil {
			lastOpenErr = scopeErr
			continue
		}
		if _, openErr := domain.OpenContent(ring, scope, keyID, title); openErr != nil {
			lastOpenErr = openErr
			continue
		}
		return probeResult{opened: true}, nil
	}
	if err := rows.Err(); err != nil {
		return probeResult{}, fmt.Errorf("iterate agent_feedback.title: %w", err)
	}
	return probeResult{openErr: lastOpenErr}, nil
}

func probeBreadcrumbRow(ctx context.Context, querier Querier, keyID string, ring domain.SecretKeyRing) (probeResult, error) {
	rows, err := querier.Query(ctx, fmt.Sprintf(`
		SELECT bc.thread_id, COALESCE(a.user_id, m.owner_user_id, 0), bc.line
		FROM breadcrumbs bc
		LEFT JOIN agents a ON a.id = bc.to_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE bc.content_key_id = $1
		LIMIT %d
	`, maxStartupProbeRowsPerTable), keyID)
	if err != nil {
		return probeResult{}, fmt.Errorf("probe breadcrumbs.line: %w", err)
	}
	defer rows.Close()

	var lastOpenErr error
	for rows.Next() {
		var threadID *int64
		var ownerUserID *int64
		var line string
		if scanErr := rows.Scan(&threadID, &ownerUserID, &line); scanErr != nil {
			return probeResult{}, fmt.Errorf("scan breadcrumbs.line: %w", scanErr)
		}
		var ownerID int64
		if ownerUserID != nil {
			ownerID = *ownerUserID
		}
		scope, scopeErr := breadcrumbLineScope(threadID, ownerID)
		if scopeErr != nil {
			lastOpenErr = scopeErr
			continue
		}
		if _, openErr := domain.OpenContent(ring, scope, keyID, line); openErr != nil {
			lastOpenErr = openErr
			continue
		}
		return probeResult{opened: true}, nil
	}
	if err := rows.Err(); err != nil {
		return probeResult{}, fmt.Errorf("iterate breadcrumbs.line: %w", err)
	}
	return probeResult{openErr: lastOpenErr}, nil
}
