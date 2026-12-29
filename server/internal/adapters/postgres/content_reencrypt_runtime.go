package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptActionsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("a", "a.parameters IS NOT NULL OR a.result IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT a.id, `+actionOwnerUserIDSQL("a")+`, a.parameters, a.result, a.content_key_id
		FROM actions a
		WHERE a.id > $1`+filterSQL+`
		ORDER BY a.id ASC
		LIMIT $2
		FOR UPDATE OF a
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock actions batch: %w", err)
	}
	type actionRow struct {
		id          int64
		ownerUserID int64
		parameters  []byte
		result      []byte
		keyID       *string
	}
	var items []actionRow
	for rows.Next() {
		var item actionRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.parameters, &item.result, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan actions batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate actions batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		hasContent := len(item.parameters) > 0 || len(item.result) > 0
		plan := planContentRow(target, ring, item.keyID, hasContent)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		if item.ownerUserID <= 0 {
			res.Unreadable++
			continue
		}
		plainParams, err1 := crypto.openActionJSON(item.ownerUserID, "parameters", item.keyID, item.parameters)
		plainResult, err2 := crypto.openActionJSON(item.ownerUserID, "result", item.keyID, item.result)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealActionFields(item.ownerUserID, nil, plainParams, plainResult)
		if sealErr != nil {
			return res, fmt.Errorf("seal action %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE actions SET parameters = $2, result = $3, content_key_id = $4 WHERE id = $1
		`, item.id, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update action %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptHandoffsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("h", "h.handoff_note IS NOT NULL OR h.reason IS NOT NULL OR h.parameters IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT h.id, `+handoffOwnerUserIDSQL("h")+`, h.handoff_note, h.reason, h.parameters, h.content_key_id
		FROM handoffs h
		WHERE h.id > $1`+filterSQL+`
		ORDER BY h.id ASC
		LIMIT $2
		FOR UPDATE OF h
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock handoffs batch: %w", err)
	}
	type handoffRow struct {
		id          int64
		ownerUserID int64
		handoffNote *string
		reason      *string
		parameters  []byte
		keyID       *string
	}
	var items []handoffRow
	for rows.Next() {
		var item handoffRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.handoffNote, &item.reason, &item.parameters, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan handoffs batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate handoffs batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		hasContent := item.handoffNote != nil || item.reason != nil || len(item.parameters) > 0
		plan := planContentRow(target, ring, item.keyID, hasContent)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		if item.ownerUserID <= 0 {
			res.Unreadable++
			continue
		}
		plainNote, err1 := crypto.openHandoffOptText(item.ownerUserID, "handoff_note", item.keyID, item.handoffNote)
		plainReason, err2 := crypto.openHandoffOptText(item.ownerUserID, "reason", item.keyID, item.reason)
		plainParams, err3 := crypto.openHandoffJSON(item.ownerUserID, item.keyID, item.parameters)
		if err1 != nil || err2 != nil || err3 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealHandoffFields(item.ownerUserID, nil, plainNote, plainReason, plainParams)
		if sealErr != nil {
			return res, fmt.Errorf("seal handoff %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE handoffs SET handoff_note = $2, reason = $3, parameters = $4, content_key_id = $5 WHERE id = $1
		`, item.id, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update handoff %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptPermissionRequestsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("pr", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT pr.id, `+permissionRequestOwnerUserIDSQL("pr")+`, pr.input, pr.options, pr.reason, pr.content_key_id
		FROM permission_requests pr
		WHERE pr.id > $1`+filterSQL+`
		ORDER BY pr.id ASC
		LIMIT $2
		FOR UPDATE OF pr
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock permission_requests batch: %w", err)
	}
	type permRow struct {
		id          int64
		ownerUserID int64
		input       []byte
		options     []byte
		reason      *string
		keyID       *string
	}
	var items []permRow
	for rows.Next() {
		var item permRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.input, &item.options, &item.reason, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan permission_requests batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate permission_requests batch: %w", err)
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
		if item.ownerUserID <= 0 {
			res.Unreadable++
			continue
		}
		plainInput, err1 := crypto.openPermissionJSON(item.ownerUserID, "input", item.keyID, item.input)
		plainOpts, err2 := crypto.openPermissionJSON(item.ownerUserID, "options", item.keyID, item.options)
		plainReason, err3 := crypto.readOptionalContentTextPtr(domain.OwnerContentScope("permission_requests", "reason", item.ownerUserID), item.keyID, item.reason)
		if err1 != nil || err2 != nil || err3 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealPermissionRequestFields(item.ownerUserID, nil, plainInput, plainOpts, plainReason)
		if sealErr != nil {
			return res, fmt.Errorf("seal permission_request %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE permission_requests SET input = $2, options = $3, reason = $4, content_key_id = $5 WHERE id = $1
		`, item.id, nullableJSON(sealed.input), sealed.options, sealed.reason, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update permission_request %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptPresetsBatch(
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
		SELECT id, owner_user_id, title, content, content_key_id
		FROM presets
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock presets batch: %w", err)
	}
	type presetRow struct {
		id          int64
		ownerUserID int64
		title       string
		content     string
		keyID       *string
	}
	var items []presetRow
	for rows.Next() {
		var item presetRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.title, &item.content, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan presets batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate presets batch: %w", err)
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
		plainTitle, err1 := crypto.readContentText(domain.OwnerContentScope("presets", "title", item.ownerUserID), item.keyID, item.title)
		plainBody, err2 := crypto.readContentText(domain.OwnerContentScope("presets", "content", item.ownerUserID), item.keyID, item.content)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealPresetFields(item.ownerUserID, nil, plainTitle, plainBody)
		if sealErr != nil {
			return res, fmt.Errorf("seal preset %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE presets SET title = $2, content = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealed.title, sealed.content, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update preset %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptSessionsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("sess", "sess.task_contract IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT sess.id, `+sessionOwnerUserIDSQL("sess.id")+`, sess.task_contract, sess.content_key_id
		FROM sessions sess
		WHERE sess.id > $1`+filterSQL+`
		ORDER BY sess.id ASC
		LIMIT $2
		FOR UPDATE OF sess
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock sessions batch: %w", err)
	}
	type sessRow struct {
		id           int64
		ownerUserID  int64
		taskContract []byte
		keyID        *string
	}
	var items []sessRow
	for rows.Next() {
		var item sessRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.taskContract, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan sessions batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate sessions batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, len(item.taskContract) > 0)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		if item.ownerUserID <= 0 {
			res.Unreadable++
			continue
		}
		plainContract, openErr := crypto.openSessionTaskContract(item.ownerUserID, item.keyID, item.taskContract)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		storedContract, nextKey, sealErr := crypto.sealSessionTaskContract(item.ownerUserID, nil, plainContract)
		if sealErr != nil {
			return res, fmt.Errorf("seal session %d task_contract: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE sessions SET task_contract = $2, content_key_id = $3 WHERE id = $1
		`, item.id, nullableJSON(storedContract), nextKey); execErr != nil {
			return res, fmt.Errorf("update session %d task_contract: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptServedWelcomesBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("sw", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT sw.session_id, `+sessionOwnerUserIDSQL("sw.session_id")+`, sw.body, sw.content_key_id
		FROM served_welcomes sw
		WHERE sw.session_id > $1`+filterSQL+`
		ORDER BY sw.session_id ASC
		LIMIT $2
		FOR UPDATE OF sw
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock served_welcomes batch: %w", err)
	}
	type welcomeRow struct {
		sessionID   int64
		ownerUserID int64
		body        string
		keyID       *string
	}
	var items []welcomeRow
	for rows.Next() {
		var item welcomeRow
		if scanErr := rows.Scan(&item.sessionID, &item.ownerUserID, &item.body, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan served_welcomes batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate served_welcomes batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.sessionID
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		if item.ownerUserID <= 0 {
			res.Unreadable++
			continue
		}
		scope := domain.OwnerContentScope("served_welcomes", "body", item.ownerUserID)
		plainBody, openErr := crypto.readContentText(scope, item.keyID, item.body)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		storedBody, nextKey, sealErr := crypto.sealContentText(scope, plainBody)
		if sealErr != nil {
			return res, fmt.Errorf("seal served_welcome %d: %w", item.sessionID, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE served_welcomes SET body = $2, content_key_id = $3 WHERE session_id = $1
		`, item.sessionID, storedBody, nextKey); execErr != nil {
			return res, fmt.Errorf("update served_welcome %d: %w", item.sessionID, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
