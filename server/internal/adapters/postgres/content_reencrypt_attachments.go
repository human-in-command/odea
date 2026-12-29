package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptAgentFeedbackBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("af", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT af.id, `+feedbackOwnerUserIDSQL("af")+`, af.thread_id, af.title, af.detail, af.triage_note, af.content_key_id
		FROM agent_feedback af
		WHERE af.id > $1`+filterSQL+`
		ORDER BY af.id ASC
		LIMIT $2
		FOR UPDATE OF af
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock agent_feedback batch: %w", err)
	}
	type feedbackRow struct {
		id          int64
		ownerUserID int64
		threadID    *int64
		title       string
		detail      string
		triageNote  string
		keyID       *string
	}
	var items []feedbackRow
	for rows.Next() {
		var item feedbackRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.threadID, &item.title, &item.detail, &item.triageNote, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan agent_feedback batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate agent_feedback batch: %w", err)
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
		if _, scopeErr := feedbackContentScope(item.ownerUserID, item.threadID, "title"); scopeErr != nil {
			res.Unreadable++
			continue
		}
		plainTitle, plainDetail, plainTriage, openErr := crypto.openAgentFeedbackFields(item.ownerUserID, item.threadID, item.keyID, item.title, item.detail, item.triageNote)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealAgentFeedbackFields(nil, item.ownerUserID, item.threadID, plainTitle, plainDetail, plainTriage)
		if sealErr != nil {
			return res, fmt.Errorf("seal agent_feedback %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE agent_feedback SET title = $2, detail = $3, triage_note = $4, content_key_id = $5 WHERE id = $1
		`, item.id, sealed.title, sealed.detail, sealed.triageNote, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update agent_feedback %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func (r *ContentRepo) ListAttachmentsForReencrypt(
	ctx context.Context,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	afterID int64,
	limit int,
	actionableOnly bool,
) ([]domain.Attachment, error) {
	if limit <= 0 {
		limit = 100
	}
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	args := append([]any{afterID, limit}, extraArgs...)
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, thread_id, name, content_type, size_bytes, sha256, object_key, content_key_id
		FROM attachments
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("list attachments for re-encryption: %w", err)
	}
	defer rows.Close()

	var out []domain.Attachment
	for rows.Next() {
		var att domain.Attachment
		if scanErr := rows.Scan(&att.ID, &att.ThreadID, &att.Name, &att.ContentType, &att.SizeBytes, &att.SHA256, &att.ObjectKey, &att.ContentKeyID); scanErr != nil {
			return nil, fmt.Errorf("scan attachment for re-encryption: %w", scanErr)
		}
		out = append(out, att)
	}
	return out, rows.Err()
}

func (r *ContentRepo) SwapAttachmentEncryption(
	ctx context.Context,
	attID int64,
	expectedObjectKey string,
	expectedKeyID *string,
	nextName string,
	nextObjectKey string,
	nextKeyID *string,
) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE attachments
		SET name = $1, object_key = $2, content_key_id = $3
		WHERE id = $4
		  AND object_key = $5
		  AND content_key_id IS NOT DISTINCT FROM $6
	`, nextName, nextObjectKey, nextKeyID, attID, expectedObjectKey, expectedKeyID)
	if err != nil {
		return false, fmt.Errorf("swap attachment %d encryption: %w", attID, err)
	}
	return tag.RowsAffected() == 1, nil
}
