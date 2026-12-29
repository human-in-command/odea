package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptThreadsBatch(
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
		SELECT id, subject, goal, conclusion, human_quote, content_key_id, owner_user_id, team_id, search_marks
		FROM threads
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock threads batch: %w", err)
	}
	type threadRow struct {
		id          int64
		subject     string
		goal        *string
		conclusion  *string
		humanQuote  *string
		keyID       *string
		ownerUserID *int64
		teamID      *int64
		searchMarks []int64
	}
	var items []threadRow
	for rows.Next() {
		var item threadRow
		if scanErr := rows.Scan(&item.id, &item.subject, &item.goal, &item.conclusion, &item.humanQuote, &item.keyID, &item.ownerUserID, &item.teamID, &item.searchMarks); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan threads batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate threads batch: %w", err)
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
		plainSubj, err1 := crypto.readThreadText(item.id, "subject", item.keyID, item.subject)
		plainGoal, err2 := crypto.readOptionalThreadTextPtr(item.id, "goal", item.keyID, item.goal)
		plainConc, err3 := crypto.readOptionalThreadTextPtr(item.id, "conclusion", item.keyID, item.conclusion)
		plainQuot, err4 := crypto.readOptionalThreadTextPtr(item.id, "human_quote", item.keyID, item.humanQuote)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			res.Unreadable++
			continue
		}
		sealed, sealErr := crypto.sealThreadFields(item.id, item.ownerUserID, item.teamID, plainSubj, plainGoal, plainConc, plainQuot)
		if sealErr != nil {
			return res, fmt.Errorf("seal thread %d: %w", item.id, sealErr)
		}
		if plan == rowPlanVerifyCurrent {
			if item.searchMarks == nil && len(sealed.searchMarks) > 0 {
				if _, execErr := querier.Exec(ctx, `UPDATE threads SET search_marks = $2 WHERE id = $1`, item.id, sealed.searchMarks); execErr != nil {
					return res, fmt.Errorf("backfill thread %d search marks: %w", item.id, execErr)
				}
				res.Resealed++
				continue
			}
			res.Current++
			continue
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE threads
			SET subject = $2, goal = $3, conclusion = $4, human_quote = $5, content_key_id = $6, search_marks = $7
			WHERE id = $1
		`, item.id, sealed.subject, sealed.goal, sealed.conclusion, sealed.humanQuote, sealed.keyID, sealed.searchMarks); execErr != nil {
			return res, fmt.Errorf("update thread %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

type messageBatchItem struct {
	id          int64
	row         storedMessageContentRow
	deletedAt   *time.Time
	fingerprint *string
	searchMarks []int64
}

func loadMessagesBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) ([]messageBatchItem, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("m", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT m.id, m.thread_id, COALESCE(m.owner_user_id, t.owner_user_id), COALESCE(m.team_id, t.team_id),
		       m.kind, COALESCE(m.event, ''), m.content_key_id,
		       m.content, m.summary, m.options, m.evidence, m.event_data,
		       m.answer_text, m.answer_options, m.withdrawn_reason, m.deleted_at, m.deleted_reason,
		       m.launch_brief_fingerprint, m.search_marks
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		WHERE m.id > $1`+filterSQL+`
		ORDER BY m.id ASC
		LIMIT $2
		FOR UPDATE OF m
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock messages batch: %w", err)
	}
	defer rows.Close()
	var items []messageBatchItem
	for rows.Next() {
		var item messageBatchItem
		if scanErr := rows.Scan(
			&item.id, &item.row.threadID, &item.row.ownerUserID, &item.row.teamID,
			&item.row.kind, &item.row.event, &item.row.contentKeyID,
			&item.row.content, &item.row.summary, &item.row.options, &item.row.evidence, &item.row.eventData,
			&item.row.answerText, &item.row.answerOptions, &item.row.withdrawnReason, &item.deletedAt, &item.row.deletedReason,
			&item.fingerprint, &item.searchMarks,
		); scanErr != nil {
			return nil, fmt.Errorf("scan messages batch: %w", scanErr)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func applyMessageReencryptRow(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	crypto contentCrypto,
	item messageBatchItem,
	res *contentports.ContentBatchResult,
) error {
	res.NextCursor.ID = item.id
	plan := planContentRow(target, ring, item.row.contentKeyID, true)
	if plan == rowPlanCurrent {
		res.Current++
		return nil
	}
	plain, openErr := crypto.openStoredMessageContentRow(item.row)
	if openErr != nil {
		res.Unreadable++
		return nil
	}
	plain.skipSearchMarks = item.deletedAt != nil || plain.deletedReason != nil
	sealed, sealErr := crypto.sealMessageFields(plain)
	if sealErr != nil {
		return fmt.Errorf("seal message %d: %w", item.id, sealErr)
	}
	if plan == rowPlanVerifyCurrent {
		if len(item.searchMarks) == 0 && len(sealed.searchMarks) > 0 {
			if _, execErr := querier.Exec(ctx, `UPDATE messages SET search_marks = $2 WHERE id = $1`, item.id, sealed.searchMarks); execErr != nil {
				return fmt.Errorf("backfill message %d search marks: %w", item.id, execErr)
			}
			res.Resealed++
			return nil
		}
		res.Current++
		return nil
	}
	nextFingerprint, fpErr := nextMessageLaunchBriefFingerprint(target, ring, item, plain.content)
	if fpErr != nil {
		return fmt.Errorf("recompute launch brief fingerprint for message %d: %w", item.id, fpErr)
	}
	silent := domain.IsSilentSystemMessage(item.row.kind, item.row.event, plain.eventData)
	if _, execErr := querier.Exec(ctx, `
		UPDATE messages
		SET content = $2, summary = $3, options = $4, evidence = $5, event_data = $6,
		    answer_text = $7, withdrawn_reason = $8, deleted_reason = $9,
		    content_key_id = $10, search_marks = $11, launch_brief_fingerprint = $12,
		    silent = $13
		WHERE id = $1
	`, item.id, sealed.content, sealed.summary, nullableJSON(sealed.options), nullableJSON(sealed.evidence),
		nullableJSON(sealed.eventData), sealed.answerText, sealed.withdrawnReason, sealed.deletedReason,
		sealed.contentKeyID, sealed.searchMarks, nextFingerprint, silent); execErr != nil {
		return fmt.Errorf("update message %d: %w", item.id, execErr)
	}
	recordReencryptPlanOutcome(res, plan)
	return nil
}

func nextMessageLaunchBriefFingerprint(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, item messageBatchItem, plainContent string) (*string, error) {
	if target != domain.ContentReencryptTargetEncrypt || item.fingerprint == nil {
		return item.fingerprint, nil
	}
	fpVal, err := domain.LaunchBriefFingerprint(ring, item.row.threadID, plainContent)
	if err != nil {
		return nil, err
	}
	return &fpVal, nil
}

func reencryptMessagesBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	items, err := loadMessagesBatch(ctx, querier, target, ring, cursor, limit, actionableOnly)
	if err != nil {
		return contentports.ContentBatchResult{}, err
	}
	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		if err := applyMessageReencryptRow(ctx, querier, target, ring, crypto, item, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func reencryptDecisionsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("d", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT d.id, d.thread_id, d.text, d.content_key_id, d.search_marks, t.owner_user_id, t.team_id
		FROM decisions d
		JOIN threads t ON t.id = d.thread_id
		WHERE d.id > $1`+filterSQL+`
		ORDER BY d.id ASC
		LIMIT $2
		FOR UPDATE OF d
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock decisions batch: %w", err)
	}
	type decisionRow struct {
		id          int64
		threadID    int64
		text        string
		keyID       *string
		searchMarks []int64
		ownerUserID *int64
		teamID      *int64
	}
	var items []decisionRow
	for rows.Next() {
		var item decisionRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.text, &item.keyID, &item.searchMarks, &item.ownerUserID, &item.teamID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan decisions batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate decisions batch: %w", err)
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
		plainText, openErr := crypto.readContentText(domain.ThreadContentScope("decisions", "text", item.threadID), item.keyID, item.text)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		sealed, sealErr := crypto.sealDecisionFields(item.threadID, item.ownerUserID, item.teamID, plainText)
		if sealErr != nil {
			return res, fmt.Errorf("seal decision %d: %w", item.id, sealErr)
		}
		if plan == rowPlanVerifyCurrent {
			if item.searchMarks == nil && len(sealed.searchMarks) > 0 {
				if _, execErr := querier.Exec(ctx, `UPDATE decisions SET search_marks = $2 WHERE id = $1`, item.id, sealed.searchMarks); execErr != nil {
					return res, fmt.Errorf("backfill decision %d search marks: %w", item.id, execErr)
				}
				res.Resealed++
				continue
			}
			res.Current++
			continue
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE decisions SET text = $2, content_key_id = $3, search_marks = $4 WHERE id = $1
		`, item.id, sealed.text, sealed.keyID, sealed.searchMarks); execErr != nil {
			return res, fmt.Errorf("update decision %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptRequestStatusesBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("rs", "rs.result IS NOT NULL OR rs.answer_text IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT rs.id, m.thread_id, rs.result, rs.answer_text, rs.content_key_id
		FROM request_statuses rs
		JOIN messages m ON m.id = rs.message_id
		WHERE rs.id > $1`+filterSQL+`
		ORDER BY rs.id ASC
		LIMIT $2
		FOR UPDATE OF rs
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock request_statuses batch: %w", err)
	}
	type statusRow struct {
		id         int64
		threadID   int64
		result     *string
		answerText *string
		keyID      *string
	}
	var items []statusRow
	for rows.Next() {
		var item statusRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.result, &item.answerText, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan request_statuses batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate request_statuses batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		hasContent := item.result != nil || item.answerText != nil
		plan := planContentRow(target, ring, item.keyID, hasContent)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainRes, err1 := crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "result", item.threadID), item.keyID, item.result)
		plainAns, err2 := crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", item.threadID), item.keyID, item.answerText)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealRequestStatusFields(item.threadID, plainRes, plainAns)
		if sealErr != nil {
			return res, fmt.Errorf("seal request_status %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE request_statuses SET result = $2, answer_text = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealed.result, sealed.answerText, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update request_status %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
