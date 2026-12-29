package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptBreadcrumbsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("bc", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT bc.id, bc.thread_id, COALESCE(a.user_id, m.owner_user_id, 0), bc.line, bc.content_key_id
		FROM breadcrumbs bc
		JOIN agents a ON a.id = bc.to_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE bc.id > $1`+filterSQL+`
		ORDER BY bc.id ASC
		LIMIT $2
		FOR UPDATE OF bc
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock breadcrumbs batch: %w", err)
	}
	type bcRow struct {
		id          int64
		threadID    *int64
		ownerUserID int64
		line        string
		keyID       *string
	}
	var items []bcRow
	for rows.Next() {
		var item bcRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.ownerUserID, &item.line, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan breadcrumbs batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate breadcrumbs batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		scope, scopeErr := breadcrumbLineScope(item.threadID, item.ownerUserID)
		if scopeErr != nil {
			res.Unreadable++
			continue
		}
		plainLine, openErr := crypto.readContentText(scope, item.keyID, item.line)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		storedLine, nextKey, sealErr := crypto.sealContentText(scope, plainLine)
		if sealErr != nil {
			return res, fmt.Errorf("seal breadcrumb %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `UPDATE breadcrumbs SET line = $2, content_key_id = $3 WHERE id = $1`, item.id, storedLine, nextKey); execErr != nil {
			return res, fmt.Errorf("update breadcrumb %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptWakeupsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, body, end_reason, content_key_id
		FROM wakeups
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock wakeups batch: %w", err)
	}
	type wakeupRow struct {
		id        int64
		threadID  int64
		body      string
		endReason *string
		keyID     *string
	}
	var items []wakeupRow
	for rows.Next() {
		var item wakeupRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.body, &item.endReason, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan wakeups batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate wakeups batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainBody, err1 := crypto.readContentText(domain.ThreadContentScope("wakeups", "body", item.threadID), item.keyID, item.body)
		plainEnd, err2 := crypto.readOptionalContentTextPtr(domain.ThreadContentScope("wakeups", "end_reason", item.threadID), item.keyID, item.endReason)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealWakeupFields(item.threadID, plainBody, plainEnd)
		if sealErr != nil {
			return res, fmt.Errorf("seal wakeup %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE wakeups SET body = $2, end_reason = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealed.body, sealed.endReason, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update wakeup %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptEntryRequestsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, reason, decision_note, content_key_id
		FROM entry_requests
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock entry_requests batch: %w", err)
	}
	type entryRow struct {
		id           int64
		threadID     int64
		reason       string
		decisionNote *string
		keyID        *string
	}
	var items []entryRow
	for rows.Next() {
		var item entryRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.reason, &item.decisionNote, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan entry_requests batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate entry_requests batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainReason, err1 := crypto.readContentText(domain.ThreadContentScope("entry_requests", "reason", item.threadID), item.keyID, item.reason)
		plainNote, err2 := crypto.readOptionalContentTextPtr(domain.ThreadContentScope("entry_requests", "decision_note", item.threadID), item.keyID, item.decisionNote)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealEntryRequestFields(nil, item.threadID, plainReason, plainNote)
		if sealErr != nil {
			return res, fmt.Errorf("seal entry_request %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE entry_requests SET reason = $2, decision_note = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealed.reason, sealed.decisionNote, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update entry_request %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptThreadPinsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "note IS NOT NULL", target, ring, actionableOnly, 4)
	args := append([]any{cursor.ID, cursor.SubID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT user_id, thread_id, note, content_key_id
		FROM thread_pins
		WHERE (user_id, thread_id) > ($1, $2)`+filterSQL+`
		ORDER BY user_id ASC, thread_id ASC
		LIMIT $3
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock thread_pins batch: %w", err)
	}
	type pinRow struct {
		userID   int64
		threadID int64
		note     *string
		keyID    *string
	}
	var items []pinRow
	for rows.Next() {
		var item pinRow
		if scanErr := rows.Scan(&item.userID, &item.threadID, &item.note, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan thread_pins batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate thread_pins batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.userID
		res.NextCursor.SubID = item.threadID
		plan := planContentRow(target, ring, item.keyID, item.note != nil)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		scope := domain.ThreadContentScope("thread_pins", "note", item.threadID)
		plainNote, openErr := crypto.readOptionalContentTextPtr(scope, item.keyID, item.note)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		storedNote, nextKey, sealErr := crypto.sealOptionalContentTextPtr(scope, plainNote)
		if sealErr != nil {
			return res, fmt.Errorf("seal thread_pin (%d,%d): %w", item.userID, item.threadID, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE thread_pins SET note = $3, content_key_id = $4 WHERE user_id = $1 AND thread_id = $2
		`, item.userID, item.threadID, storedNote, nextKey); execErr != nil {
			return res, fmt.Errorf("update thread_pin (%d,%d): %w", item.userID, item.threadID, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
