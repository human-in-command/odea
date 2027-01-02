package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

var _ handoffports.HandoffWaitCauseRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) RecordHandoffWaitCause(ctx context.Context, handoffID int64, cause domain.HandoffWaitCause, since time.Time) error {
	if !cause.Valid() {
		return nil
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE handoffs
		SET wait_cause = $2,
		    waiting_since = COALESCE(waiting_since, $3)
		WHERE id = $1 AND state = 'handoff_note'
	`, handoffID, string(cause), since.UTC()); err != nil {
		return fmt.Errorf("record wait cause for handoff %d: %w", handoffID, err)
	}
	return nil
}

func (r *OrchestrationRepo) KeepHandoffNote(ctx context.Context, handoffID int64, noteText string, depositedAt time.Time) (domain.Handoff, error) {
	var out domain.Handoff
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockHandoffForUpdate(txCtx, querier,
			`h.id = $1 AND h.state = 'handoff_note' AND h.deposited_at IS NULL`, handoffID)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrConflict
		}
		sealed, err := r.crypto.sealHandoffFields(locked.ownerUserID, locked.keyID, &noteText, locked.reason, locked.parameters)
		if err != nil {
			return err
		}
		out, err = r.crypto.scanHandoffRow(querier.QueryRow(txCtx, `
			UPDATE handoffs
			SET handoff_note = $2, reason = $3, parameters = $4, content_key_id = $5, deposited_at = $6
			WHERE id = $1
			RETURNING `+handoffSelectColumns("")+`
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, depositedAt))
		return err
	})
	if errors.Is(err, domain.ErrConflict) {
		return domain.Handoff{}, domain.ErrConflict
	}
	if err != nil {
		return domain.Handoff{}, fmt.Errorf("keep the note of handoff %d: %w", handoffID, err)
	}
	return out, nil
}
