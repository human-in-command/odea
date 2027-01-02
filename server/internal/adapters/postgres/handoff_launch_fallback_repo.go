package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

var _ handoffports.HandoffLaunchFallbackRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) GetHandoffForLaunchRetry(ctx context.Context, handoffID, expectedActionID int64) (domain.Handoff, error) {
	querier := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(querier.QueryRow(ctx, `
		SELECT `+handoffSelectColumns("")+`
		FROM handoffs
		WHERE id = $1 AND state = 'launch' AND action_id = $2
		FOR UPDATE
	`, handoffID, expectedActionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Handoff{}, domain.ErrConflict
	}
	if err != nil {
		return domain.Handoff{}, fmt.Errorf("lock handoff %d for launch retry: %w", handoffID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) RepointHandoffFallbackLaunch(
	ctx context.Context,
	handoffID, newActionID int64,
	parameters []byte,
	dueAt time.Time,
) (domain.Handoff, error) {
	var out domain.Handoff
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		row, ok, err := r.crypto.lockHandoffForUpdate(txCtx, querier, "id = $1 AND state = 'launch'", handoffID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConflict
		}
		sealed, err := r.crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, row.reason, parameters)
		if err != nil {
			return err
		}
		updated, err := r.crypto.scanHandoffRow(querier.QueryRow(txCtx, `
			UPDATE handoffs
			SET action_id = $2,
			    handoff_note = $3,
			    reason = $4,
			    parameters = $5,
			    content_key_id = $6,
			    due_at = $7
			WHERE id = $1 AND state = 'launch'
			RETURNING `+handoffSelectColumns("")+`
		`, handoffID, newActionID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, dueAt.UTC()))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrConflict
		}
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("repoint handoff %d launch action %d: %w", handoffID, newActionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) RestoreHibernatedHandoff(
	ctx context.Context,
	handoffID int64,
	parameters []byte,
) (domain.Handoff, error) {
	var out domain.Handoff
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		row, ok, err := r.crypto.lockHandoffForUpdate(txCtx, querier, "id = $1 AND state = 'launch' AND trigger_kind = 'hibernate'", handoffID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConflict
		}
		sealed, err := r.crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, row.reason, parameters)
		if err != nil {
			return err
		}
		updated, err := r.crypto.scanHandoffRow(querier.QueryRow(txCtx, `
			UPDATE handoffs
			SET state = 'hibernated',
			    action_id = NULL,
			    due_at = NULL,
			    handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5
			WHERE id = $1 AND state = 'launch' AND trigger_kind = 'hibernate'
			RETURNING `+handoffSelectColumns("")+`
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrConflict
		}
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("restore hibernated handoff %d: %w", handoffID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) UpdateHandoffParameters(ctx context.Context, handoffID int64, parameters []byte) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		row, ok, err := r.crypto.lockHandoffForUpdate(txCtx, querier, "id = $1", handoffID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		sealed, err := r.crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, row.reason, parameters)
		if err != nil {
			return err
		}
		_, err = querier.Exec(txCtx, `
			UPDATE handoffs
			SET handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5
			WHERE id = $1
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID)
		if err != nil {
			return fmt.Errorf("update handoff %d parameters: %w", handoffID, err)
		}
		return nil
	})
}
