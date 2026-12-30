package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadStepRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListThreadSteps(ctx context.Context, threadID int64) ([]domain.ThreadStep, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, thread_id, body, status, added_at, added_by, status_at, updated_at, content_key_id
		FROM thread_steps
		WHERE thread_id = $1
		ORDER BY id ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread %d steps: %w", threadID, err)
	}
	defer rows.Close()

	scope := domain.ThreadContentScope("thread_steps", "body", threadID)
	out := make([]domain.ThreadStep, 0)
	for rows.Next() {
		var (
			step       domain.ThreadStep
			storedBody string
			status     string
			keyID      *string
		)
		if err := rows.Scan(
			&step.ID,
			&step.ThreadID,
			&storedBody,
			&status,
			&step.AddedAt,
			&step.AddedBy,
			&step.StatusAt,
			&step.UpdatedAt,
			&keyID,
		); err != nil {
			return nil, fmt.Errorf("scan step for thread %d: %w", threadID, err)
		}
		plainBody, err := r.crypto.readContentText(scope, keyID, storedBody)
		if err != nil {
			return nil, fmt.Errorf("open step %d body in thread %d: %w", step.ID, threadID, err)
		}
		step.Body = plainBody
		step.Status = domain.ThreadStepStatus(status)
		out = append(out, step)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate steps for thread %d: %w", threadID, err)
	}
	return out, nil
}

func (r *MessagingRepo) ReplaceThreadSteps(ctx context.Context, threadID int64, plan domain.ThreadStepsPlan) ([]domain.ThreadStep, error) {
	querier := QuerierFromContext(ctx, r.pool)
	scope := domain.ThreadContentScope("thread_steps", "body", threadID)

	toDelete := collectStepDeleteIDs(plan)
	if len(toDelete) > 0 {
		if _, err := querier.Exec(ctx, `
			DELETE FROM thread_steps
			WHERE thread_id = $1 AND id = ANY($2::bigint[])
		`, threadID, toDelete); err != nil {
			return nil, fmt.Errorf("delete steps for thread %d: %w", threadID, err)
		}
	}

	if err := r.updateInPlaceSteps(ctx, querier, threadID, scope, plan, false); err != nil {
		return nil, err
	}
	if err := r.updateInPlaceSteps(ctx, querier, threadID, scope, plan, true); err != nil {
		return nil, err
	}

	out := make([]domain.ThreadStep, len(plan.Final))
	copy(out, plan.Final)
	for i := plan.ReinsertFrom; i < len(out); i++ {
		step := out[i]
		step.ThreadID = threadID
		storedBody, keyID, err := r.crypto.sealContentText(scope, step.Body)
		if err != nil {
			return nil, fmt.Errorf("seal step body in thread %d: %w", threadID, err)
		}
		var insertedID int64
		if err := querier.QueryRow(ctx, `
			INSERT INTO thread_steps (
				thread_id, body, status, added_at, added_by, status_at, updated_at, content_key_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, threadID, storedBody, string(step.Status), step.AddedAt, step.AddedBy, step.StatusAt, step.UpdatedAt, keyID).Scan(&insertedID); err != nil {
			return nil, fmt.Errorf("insert step in thread %d: %w", threadID, err)
		}
		step.ID = insertedID
		out[i] = step
	}
	return out, nil
}

func collectStepDeleteIDs(plan domain.ThreadStepsPlan) []int64 {
	toDelete := make([]int64, 0, len(plan.DeleteIDs)+len(plan.Final))
	toDelete = append(toDelete, plan.DeleteIDs...)
	for i := plan.ReinsertFrom; i < len(plan.Final); i++ {
		if plan.Final[i].ID > 0 {
			toDelete = append(toDelete, plan.Final[i].ID)
		}
	}
	return toDelete
}

func (r *MessagingRepo) updateInPlaceSteps(
	ctx context.Context,
	querier Querier,
	threadID int64,
	scope domain.ContentScope,
	plan domain.ThreadStepsPlan,
	inProgressPass bool,
) error {
	limit := plan.ReinsertFrom
	if limit > len(plan.Final) {
		limit = len(plan.Final)
	}
	for i := 0; i < limit; i++ {
		if i >= len(plan.ModifiedInPlace) || !plan.ModifiedInPlace[i] {
			continue
		}
		step := plan.Final[i]
		isInProgress := step.Status == domain.ThreadStepStatusInProgress
		if isInProgress != inProgressPass {
			continue
		}
		storedBody, keyID, err := r.crypto.sealContentText(scope, step.Body)
		if err != nil {
			return fmt.Errorf("seal updated step %d in thread %d: %w", step.ID, threadID, err)
		}
		if _, err := querier.Exec(ctx, `
			UPDATE thread_steps
			SET body = $3,
			    status = $4,
			    status_at = $5,
			    updated_at = $6,
			    content_key_id = $7
			WHERE thread_id = $1 AND id = $2
		`, threadID, step.ID, storedBody, string(step.Status), step.StatusAt, step.UpdatedAt, keyID); err != nil {
			return fmt.Errorf("update step %d in thread %d: %w", step.ID, threadID, err)
		}
	}
	return nil
}
