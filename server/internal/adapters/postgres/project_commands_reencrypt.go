package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type sealedProjectCommandsRow struct {
	id          int64
	ownerUserID int64
	commands    string
	keyID       *string
}

func lockProjectCommandsBatch(
	ctx context.Context,
	querier Querier,
	filterSQL string,
	args []any,
) ([]sealedProjectCommandsRow, error) {
	rows, err := querier.Query(ctx, `
		SELECT id, owner_user_id, commands, content_key_id
		FROM project_command_sets
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock project_command_sets batch: %w", err)
	}
	defer rows.Close()
	var items []sealedProjectCommandsRow
	for rows.Next() {
		var item sealedProjectCommandsRow
		if err := rows.Scan(&item.id, &item.ownerUserID, &item.commands, &item.keyID); err != nil {
			return nil, fmt.Errorf("scan project_command_sets batch: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project_command_sets batch: %w", err)
	}
	return items, nil
}

func reencryptProjectCommandsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	items, err := lockProjectCommandsBatch(ctx, querier, filterSQL, append([]any{cursor.ID, limit}, extraArgs...))
	if err != nil {
		return contentports.ContentBatchResult{}, err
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
		scope := domain.OwnerContentScope("project_command_sets", "commands", item.ownerUserID)
		plain, openErr := crypto.readContentText(scope, item.keyID, item.commands)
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
			return res, fmt.Errorf("seal project_command_sets %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE project_command_sets SET commands = $2, content_key_id = $3 WHERE id = $1
		`, item.id, stored, keyID); execErr != nil {
			return res, fmt.Errorf("update project_command_sets %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}
