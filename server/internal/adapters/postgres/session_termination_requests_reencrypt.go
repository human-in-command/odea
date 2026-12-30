package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptSessionTerminationRequestsBatch(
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
		SELECT id, owner_user_id, reason, content_key_id
		FROM session_termination_requests
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock session_termination_requests batch: %w", err)
	}
	type reasonRow struct {
		id          int64
		ownerUserID int64
		reason      string
		keyID       *string
	}
	var items []reasonRow
	for rows.Next() {
		var item reasonRow
		if scanErr := rows.Scan(&item.id, &item.ownerUserID, &item.reason, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan session_termination_requests batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate session_termination_requests batch: %w", err)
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
		scope := terminationRequestReasonScope(item.ownerUserID)
		plain, openErr := crypto.readContentText(scope, item.keyID, item.reason)
		if openErr != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		stored, keyID, sealErr := crypto.sealContentText(scope, plain)
		if sealErr != nil {
			return res, fmt.Errorf("seal session_termination_requests %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE session_termination_requests SET reason = $2, content_key_id = $3 WHERE id = $1
		`, item.id, stored, keyID); execErr != nil {
			return res, fmt.Errorf("update session_termination_requests %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
