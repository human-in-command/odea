package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptBlockProposalsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "content IS NOT NULL OR caption IS NOT NULL OR reason IS NOT NULL OR decision_reason IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, content, caption, reason, decision_reason, content_key_id
		FROM block_proposals
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock block_proposals batch: %w", err)
	}
	type propRow struct {
		id             int64
		threadID       int64
		content        *string
		caption        *string
		reason         *string
		decisionReason *string
		keyID          *string
	}
	var items []propRow
	for rows.Next() {
		var item propRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.content, &item.caption, &item.reason, &item.decisionReason, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan block_proposals batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate block_proposals batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		hasContent := item.content != nil || item.caption != nil || item.reason != nil || item.decisionReason != nil
		plan := planContentRow(target, ring, item.keyID, hasContent)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainContent, err1 := crypto.openOptText("block_proposals", "content", item.threadID, item.keyID, item.content)
		plainCaption, err2 := crypto.openOptText("block_proposals", "caption", item.threadID, item.keyID, item.caption)
		plainReason, err3 := crypto.openOptText("block_proposals", "reason", item.threadID, item.keyID, item.reason)
		plainDecReason, err4 := crypto.openOptText("block_proposals", "decision_reason", item.threadID, item.keyID, item.decisionReason)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealProposal(item.threadID, plainContent, plainCaption, plainReason, plainDecReason)
		if sealErr != nil {
			return res, fmt.Errorf("seal block_proposal %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE block_proposals SET content = $2, caption = $3, reason = $4, decision_reason = $5, content_key_id = $6 WHERE id = $1
		`, item.id, sealed.content, sealed.caption, sealed.reason, sealed.decisionReason, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update block_proposal %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptBlockRemarksBatch(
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
		SELECT id, thread_id, body, anchor, content_key_id
		FROM block_remarks
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock block_remarks batch: %w", err)
	}
	type remarkRow struct {
		id       int64
		threadID int64
		body     string
		anchor   []byte
		keyID    *string
	}
	var items []remarkRow
	for rows.Next() {
		var item remarkRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.body, &item.anchor, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan block_remarks batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate block_remarks batch: %w", err)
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
		plainBody, err1 := crypto.openText("block_remarks", "body", item.threadID, item.keyID, item.body)
		plainAnchor, err2 := crypto.openOptJSON("block_remarks", "anchor", item.threadID, item.keyID, item.anchor)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealedBody, key1, err1 := crypto.sealText("block_remarks", "body", item.threadID, plainBody)
		sealedAnchor, key2, err2 := crypto.sealOptJSON("block_remarks", "anchor", item.threadID, plainAnchor)
		if err1 != nil || err2 != nil {
			return res, fmt.Errorf("seal block_remark %d: %w", item.id, firstNonNilErr(err1, err2))
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE block_remarks SET body = $2, anchor = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealedBody, nullableJSON(sealedAnchor), firstKeyID(key1, key2)); execErr != nil {
			return res, fmt.Errorf("update block_remark %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptSecretsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "note IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, note, content_key_id
		FROM secrets
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock secrets batch: %w", err)
	}
	type secretRow struct {
		id       int64
		threadID int64
		note     *string
		keyID    *string
	}
	var items []secretRow
	for rows.Next() {
		var item secretRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.note, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan secrets batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate secrets batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, item.note != nil)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		scope := domain.ThreadContentScope("secrets", "note", item.threadID)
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
			return res, fmt.Errorf("seal secret %d note: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `UPDATE secrets SET note = $2, content_key_id = $3 WHERE id = $1`, item.id, storedNote, nextKey); execErr != nil {
			return res, fmt.Errorf("update secret %d note: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
