package postgres

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

var _ contentports.ContentReencryptionStore = (*ContentRepo)(nil)

type contentTableBatchFn func(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error)

type contentUsageTableSpec struct {
	table         string
	hasContentSQL string
}

var contentUsageTableSpecs = []contentUsageTableSpec{
	{table: "actions", hasContentSQL: "parameters IS NOT NULL OR result IS NOT NULL"},
	{table: "agent_feedback"},
	{table: "attachments"},
	{table: "block_proposals", hasContentSQL: "content IS NOT NULL OR caption IS NOT NULL OR reason IS NOT NULL OR decision_reason IS NOT NULL"},
	{table: "block_remarks"},
	{table: "block_versions", hasContentSQL: "content IS NOT NULL OR caption IS NOT NULL"},
	{table: "blocks", hasContentSQL: "content IS NOT NULL OR caption IS NOT NULL OR choices IS NOT NULL"},
	{table: "breadcrumbs"},
	{table: "crew_agreements"},
	{table: "crews"},
	{table: "decisions"},
	{table: "deck_rounds"},
	{table: "decks"},
	{table: "documents"},
	{table: "entry_requests"},
	{table: "gateway_proposals"},
	{table: "handoffs", hasContentSQL: "handoff_note IS NOT NULL OR reason IS NOT NULL OR parameters IS NOT NULL"},
	{table: "launch_refusals"},
	{table: "mandate_transfers"},
	{table: "messages"},
	{table: "pending_agent_invites"},
	{table: "permission_requests"},
	{table: "presets"},
	{table: "project_command_sets"},
	{table: "request_statuses", hasContentSQL: "result IS NOT NULL OR answer_text IS NOT NULL"},
	{table: "secrets", hasContentSQL: "note IS NOT NULL"},
	{table: "served_welcomes"},
	{table: "session_termination_requests"},
	{table: "sessions", hasContentSQL: "task_contract IS NOT NULL"},
	{table: "structure_change_answers", hasContentSQL: "reason IS NOT NULL"},
	{table: "structure_changes", hasContentSQL: "reason IS NOT NULL OR crew_name IS NOT NULL"},
	{table: "structure_versions"},
	{table: "thread_pins", hasContentSQL: "note IS NOT NULL"},
	{table: "thread_steps"},
	{table: "threads"},
	{table: "wakeups"},
}

var contentTableBatchHandlers = map[string]contentTableBatchFn{
	"actions":                      reencryptActionsBatch,
	"agent_feedback":               reencryptAgentFeedbackBatch,
	"block_proposals":              reencryptBlockProposalsBatch,
	"block_remarks":                reencryptBlockRemarksBatch,
	"block_versions":               reencryptBlockVersionsBatch,
	"blocks":                       reencryptBlocksBatch,
	"breadcrumbs":                  reencryptBreadcrumbsBatch,
	"crew_agreements":              makeOwnerTextsBatchFn(crewAgreementTexts),
	"crews":                        makeOwnerTextsBatchFn(crewTexts),
	"decisions":                    reencryptDecisionsBatch,
	"deck_rounds":                  reencryptDeckRoundsBatch,
	"decks":                        reencryptDecksBatch,
	"documents":                    reencryptDocumentsBatch,
	"entry_requests":               reencryptEntryRequestsBatch,
	"gateway_proposals":            makeSingleThreadTextBatchFn("gateway_proposals", "reason"),
	"handoffs":                     reencryptHandoffsBatch,
	"launch_refusals":              makeOwnerTextsBatchFn(launchRefusalTexts),
	"mandate_transfers":            makeSingleThreadTextBatchFn("mandate_transfers", "line"),
	"messages":                     reencryptMessagesBatch,
	"pending_agent_invites":        makeSingleThreadTextBatchFn("pending_agent_invites", "reason"),
	"permission_requests":          reencryptPermissionRequestsBatch,
	"presets":                      reencryptPresetsBatch,
	"project_command_sets":         reencryptProjectCommandsBatch,
	"request_statuses":             reencryptRequestStatusesBatch,
	"secrets":                      reencryptSecretsBatch,
	"served_welcomes":              reencryptServedWelcomesBatch,
	"session_termination_requests": reencryptSessionTerminationRequestsBatch,
	"sessions":                     reencryptSessionsBatch,
	"structure_change_answers":     makeOwnerTextsBatchFn(structureAnswerTexts),
	"structure_changes":            makeOwnerTextsBatchFn(structureChangeTexts),
	"structure_versions":           makeOwnerTextsBatchFn(structureVersionTexts),
	"thread_pins":                  reencryptThreadPinsBatch,
	"thread_steps":                 makeSingleThreadTextBatchFn("thread_steps", "body"),
	"threads":                      reencryptThreadsBatch,
	"wakeups":                      reencryptWakeupsBatch,
}

func (r *ContentRepo) ReencryptTableBatch(
	ctx context.Context,
	table string,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	handler, ok := contentTableBatchHandlers[table]
	if !ok {
		return contentports.ContentBatchResult{}, fmt.Errorf("unknown content re-encryption table %q: %w", table, domain.ErrInvalidInput)
	}
	if limit <= 0 {
		limit = 100
	}
	return handler(ctx, QuerierFromContext(ctx, r.pool), target, ring, cursor, limit, actionableOnly)
}

func contentEncryptionUsageQuerySQL() string {
	parts := make([]string, 0, len(contentUsageTableSpecs)+2)
	for _, spec := range contentUsageTableSpecs {
		where := ""
		if spec.hasContentSQL != "" {
			where = " WHERE content_key_id IS NOT NULL OR (" + spec.hasContentSQL + ")"
		}
		parts = append(parts, fmt.Sprintf(
			"SELECT '%s'::text AS table_name, content_key_id, COUNT(*)::bigint AS row_count FROM %s%s GROUP BY content_key_id",
			spec.table, spec.table, where,
		))
	}
	parts = append(parts, "SELECT 'secret_plaintexts'::text AS table_name, key_id::text AS content_key_id, COUNT(*)::bigint AS row_count FROM secret_plaintexts GROUP BY key_id",
		"SELECT 'tool_account_credentials'::text AS table_name, key_id::text AS content_key_id, COUNT(*)::bigint AS row_count FROM tool_account_credentials GROUP BY key_id")
	return strings.Join(parts, "\nUNION ALL\n")
}

func queryContentEncryptionUsage(ctx context.Context, querier Querier) ([]domain.ContentKeyUsageCount, error) {
	rows, err := querier.Query(ctx, contentEncryptionUsageQuerySQL())
	if err != nil {
		return nil, fmt.Errorf("query content encryption usage: %w", err)
	}
	defer rows.Close()

	var out []domain.ContentKeyUsageCount
	for rows.Next() {
		var item domain.ContentKeyUsageCount
		if err := rows.Scan(&item.Table, &item.KeyID, &item.Count); err != nil {
			return nil, fmt.Errorf("scan content encryption usage: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate content encryption usage: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) GetContentEncryptionUsage(ctx context.Context) ([]domain.ContentKeyUsageCount, error) {
	return queryContentEncryptionUsage(ctx, QuerierFromContext(ctx, r.pool))
}

func (r *AuthRepo) GetContentEncryptionUsage(ctx context.Context) ([]domain.ContentKeyUsageCount, error) {
	if r.pool == nil {
		return nil, nil
	}
	return queryContentEncryptionUsage(ctx, QuerierFromContext(ctx, r.pool))
}

type reencryptRowPlan int

const (
	rowPlanCurrent reencryptRowPlan = iota
	rowPlanEncrypt
	rowPlanVerifyCurrent
	rowPlanRotate
	rowPlanDecrypt
)

func planContentRow(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, keyID *string, hasContent bool) reencryptRowPlan {
	if target == domain.ContentReencryptTargetPlain {
		if keyID == nil {
			return rowPlanCurrent
		}
		return rowPlanDecrypt
	}
	if keyID == nil {
		if !hasContent {
			return rowPlanCurrent
		}
		return rowPlanEncrypt
	}
	if *keyID == ring.ActiveKeyID {
		return rowPlanVerifyCurrent
	}
	return rowPlanRotate
}

func cryptoForReencryptTarget(target domain.ContentReencryptTarget, ring domain.SecretKeyRing) contentCrypto {
	mode := domain.ContentEncryptionOff
	if target == domain.ContentReencryptTargetEncrypt {
		mode = domain.ContentEncryptionOn
	}
	return contentCrypto{mode: mode, ring: ring}
}

func sortedRingKeyIDs(ring domain.SecretKeyRing, excludeActive bool) []string {
	out := make([]string, 0, len(ring.Keys))
	for keyID := range ring.Keys {
		if excludeActive && keyID == ring.ActiveKeyID {
			continue
		}
		out = append(out, keyID)
	}
	slices.Sort(out)
	return out
}

func actionableContentFilterSQL(
	alias string,
	hasContentSQL string,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	actionableOnly bool,
	argNum int,
) (string, []any) {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	if target == domain.ContentReencryptTargetPlain {
		if !actionableOnly {
			return " AND " + prefix + "content_key_id IS NOT NULL", nil
		}
		keys := sortedRingKeyIDs(ring, false)
		return fmt.Sprintf(" AND %scontent_key_id = ANY($%d::text[])", prefix, argNum), []any{keys}
	}
	if !actionableOnly {
		if hasContentSQL == "" {
			return "", nil
		}
		return fmt.Sprintf(" AND (%scontent_key_id IS NOT NULL OR (%s))", prefix, hasContentSQL), nil
	}
	former := sortedRingKeyIDs(ring, true)
	if hasContentSQL == "" {
		return fmt.Sprintf(" AND (%scontent_key_id IS NULL OR %scontent_key_id = ANY($%d::text[]))", prefix, prefix, argNum), []any{former}
	}
	return fmt.Sprintf(" AND ((%scontent_key_id IS NULL AND (%s)) OR %scontent_key_id = ANY($%d::text[]))", prefix, hasContentSQL, prefix, argNum), []any{former}
}

func recordReencryptPlanOutcome(res *contentports.ContentBatchResult, plan reencryptRowPlan) {
	if plan == rowPlanDecrypt {
		res.Decrypted++
		return
	}
	res.Resealed++
}

type singleThreadTextRow struct {
	id       int64
	threadID int64
	value    string
	keyID    *string
}

func loadSingleThreadTextBatch(
	ctx context.Context,
	querier Querier,
	table, column string,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) ([]singleThreadTextRow, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, fmt.Sprintf(
		`SELECT id, thread_id, %s, content_key_id FROM %s WHERE id > $1%s ORDER BY id ASC LIMIT $2 FOR UPDATE`,
		column, table, filterSQL,
	), args...)
	if err != nil {
		return nil, fmt.Errorf("lock %s batch: %w", table, err)
	}
	defer rows.Close()
	var items []singleThreadTextRow
	for rows.Next() {
		var item singleThreadTextRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.value, &item.keyID); scanErr != nil {
			return nil, fmt.Errorf("scan %s batch: %w", table, scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s batch: %w", table, err)
	}
	return items, nil
}

func applySingleThreadTextRow(
	ctx context.Context,
	querier Querier,
	table, column, updateSQL string,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	crypto contentCrypto,
	item singleThreadTextRow,
	res *contentports.ContentBatchResult,
) error {
	res.NextCursor.ID = item.id
	plan := planContentRow(target, ring, item.keyID, true)
	if plan == rowPlanCurrent {
		res.Current++
		return nil
	}
	scope := domain.ThreadContentScope(table, column, item.threadID)
	plainVal, openErr := crypto.readContentText(scope, item.keyID, item.value)
	if openErr != nil {
		res.Unreadable++
		return nil
	}
	if plan == rowPlanVerifyCurrent {
		res.Current++
		return nil
	}
	storedVal, nextKey, sealErr := crypto.sealContentText(scope, plainVal)
	if sealErr != nil {
		return fmt.Errorf("seal %s %d: %w", table, item.id, sealErr)
	}
	if _, execErr := querier.Exec(ctx, updateSQL, item.id, storedVal, nextKey); execErr != nil {
		return fmt.Errorf("update %s %d: %w", table, item.id, execErr)
	}
	recordReencryptPlanOutcome(res, plan)
	return nil
}

func makeSingleThreadTextBatchFn(table, column string) contentTableBatchFn {
	updateSQL := fmt.Sprintf(`UPDATE %s SET %s = $2, content_key_id = $3 WHERE id = $1`, table, column)
	return func(
		ctx context.Context,
		querier Querier,
		target domain.ContentReencryptTarget,
		ring domain.SecretKeyRing,
		cursor contentports.ContentBatchCursor,
		limit int,
		actionableOnly bool,
	) (contentports.ContentBatchResult, error) {
		items, err := loadSingleThreadTextBatch(ctx, querier, table, column, target, ring, cursor, limit, actionableOnly)
		if err != nil {
			return contentports.ContentBatchResult{}, err
		}
		res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
		crypto := cryptoForReencryptTarget(target, ring)
		for _, item := range items {
			if err := applySingleThreadTextRow(ctx, querier, table, column, updateSQL, target, ring, crypto, item, &res); err != nil {
				return res, err
			}
		}
		return res, nil
	}
}
