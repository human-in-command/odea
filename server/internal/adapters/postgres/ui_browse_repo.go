package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIBrowseRepository = (*UIRepo)(nil)

func (r *UIRepo) GetBrowseMachine(ctx context.Context, ownerUserID int64, machineName string) (uiports.UIBrowseMachine, error) {
	var m uiports.UIBrowseMachine
	err := r.q(ctx).QueryRow(ctx, `
		SELECT id, capabilities
		FROM machines
		WHERE name = $1
		  AND retired_at IS NULL
		  AND owner_user_id = $2
		LIMIT 1
	`, machineName, ownerUserID).Scan(&m.ID, &m.CapabilitiesRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, domain.ErrNotFound
	}
	if err != nil {
		return m, fmt.Errorf("lookup machine %q for browse: %w", machineName, err)
	}
	return m, nil
}

func (r *UIRepo) FindBrowseInstallation(ctx context.Context, machineID int64, tool string) (uiports.UIBrowseInstallation, error) {
	var inst uiports.UIBrowseInstallation
	var err error
	if tool != "" {
		err = r.q(ctx).QueryRow(ctx, `
			SELECT id, tool
			FROM installations
			WHERE machine_id = $1 AND tool = $2
			ORDER BY id ASC
			LIMIT 1
		`, machineID, tool).Scan(&inst.ID, &inst.Tool)
	} else {
		err = r.q(ctx).QueryRow(ctx, `
			SELECT id, tool
			FROM installations
			WHERE machine_id = $1
			ORDER BY id ASC
			LIMIT 1
		`, machineID).Scan(&inst.ID, &inst.Tool)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return inst, domain.ErrNotFound
	}
	if err != nil {
		return inst, fmt.Errorf("lookup installation for browse: %w", err)
	}
	return inst, nil
}

func (r *UIRepo) CreateBrowseAction(ctx context.Context, installationID int64, requesterHandle, actionType string, parameters []byte, now time.Time) (int64, error) {
	if err := domain.CheckGenericActionType(actionType); err != nil {
		return 0, err
	}
	q := r.q(ctx)
	sealed, err := r.crypto.sealActionInsert(ctx, q, &installationID, nil, nil, parameters, nil)
	if err != nil {
		return 0, fmt.Errorf("create browse action: %w", err)
	}
	var actionID int64
	err = q.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_installation_id, requester_kind, requester_handle,
			depth, state, parameters, content_key_id, requested_at
		)
		VALUES ($1, $2, 'operator', $3, 1, 'requested', $4, $6, $5)
		RETURNING id
	`, actionType, installationID, requesterHandle, nullableJSON(sealed.parameters), now, sealed.keyID).Scan(&actionID)
	if err != nil {
		return 0, fmt.Errorf("create browse action: %w", err)
	}
	return actionID, nil
}

func (r *UIRepo) GetBrowseActionState(ctx context.Context, actionID int64) (string, []byte, error) {
	var (
		state       string
		result      []byte
		keyID       *string
		ownerUserID int64
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT state, result, content_key_id, `+actionOwnerUserIDSQL("")+`
		FROM actions
		WHERE id = $1
	`, actionID).Scan(&state, &result, &keyID, &ownerUserID)
	if err != nil {
		return "", nil, fmt.Errorf("poll browse action %d: %w", actionID, err)
	}
	if result, err = r.crypto.openActionJSON(ownerUserID, "result", keyID, result); err != nil {
		return "", nil, fmt.Errorf("open browse action %d result: %w", actionID, err)
	}
	return state, result, nil
}

func (r *UIRepo) CancelRequestedBrowseAction(ctx context.Context, actionID int64, result []byte, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := r.q(txCtx)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q, `a.id = $1 AND a.state = 'requested'`, actionID)
		if err != nil || !found {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, result)
		if err != nil {
			return err
		}
		_, err = q.Exec(txCtx, `
			UPDATE actions
			SET state = 'cancelled', parameters = $2, result = $3, content_key_id = $4, finished_at = $5
			WHERE id = $1
		`, actionID, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, now)
		return err
	})
}
