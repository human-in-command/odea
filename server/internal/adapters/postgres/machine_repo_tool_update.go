package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.ToolUpdates = (*MachineRepo)(nil)

// GetToolUpdateTarget reads an installation of an active machine of this owner.
func (r *MachineRepo) GetToolUpdateTarget(ctx context.Context, machineID, ownerUserID int64, tool string) (machinesports.ToolUpdateTarget, error) {
	var (
		target         machinesports.ToolUpdateTarget
		installationID *int64
		name           *string
		version        *string
		available      *string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT m.id, m.name, i.id, i.tool, i.version, i.available_version, i.capabilities,
		       GREATEST(
		           (SELECT MAX(o.measured_at) FROM installations o WHERE o.machine_id = m.id),
		           (SELECT MAX(mt.last_used_at) FROM machine_tokens mt
		             WHERE mt.machine_id = m.id AND mt.revoked_at IS NULL))
		FROM machines m
		LEFT JOIN installations i ON i.machine_id = m.id AND lower(i.tool) = lower($3)
		WHERE m.id = $1 AND m.owner_user_id = $2 AND m.retired_at IS NULL
		LIMIT 1
	`, machineID, ownerUserID, tool).Scan(
		&target.MachineID, &target.Machine, &installationID, &name, &version, &available,
		&target.Capabilities, &target.LastActivityAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return target, domain.ErrNotFound
	}
	if err != nil {
		return target, fmt.Errorf("read tool update target on machine %d: %w", machineID, err)
	}
	if installationID != nil {
		target.InstallationID = *installationID
	}
	if name != nil {
		target.Tool = *name
	}
	if version != nil {
		target.Version = *version
	}
	if available != nil {
		target.AvailableVersion = *available
	}
	return target, nil
}

// FindOpenToolUpdate returns the update in progress on an installation.
func (r *MachineRepo) FindOpenToolUpdate(ctx context.Context, installationID int64) (int64, string, error) {
	var (
		actionID int64
		state    string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT id, state
		FROM actions
		WHERE target_installation_id = $1 AND type = $2 AND state IN ('requested', 'in_progress')
	`, installationID, domain.ActionTypeHostToolUpdate).Scan(&actionID, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", domain.ErrNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("find open tool update of installation %d: %w", installationID, err)
	}
	return actionID, state, nil
}

// CreateToolUpdateAction writes the owner's request. The type is written here and
// nowhere else (domain.CheckGenericActionType); actions_one_open_tool_update
// keeps one in progress per installation.
func (r *MachineRepo) CreateToolUpdateAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	sealed, err := r.crypto.sealActionInsert(ctx, querier, &installationID, nil, nil, parameters, nil)
	if err != nil {
		return 0, fmt.Errorf("create tool update action: %w", err)
	}
	var actionID int64
	err = querier.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_installation_id, requester_kind, requester_handle,
			depth, state, parameters, content_key_id, requested_at
		)
		VALUES ($1, $2, 'operator', $3, 1, 'requested', $4, $6, $5)
		ON CONFLICT DO NOTHING
		RETURNING id
	`, domain.ActionTypeHostToolUpdate, installationID, requesterHandle, nullableJSON(sealed.parameters), now, sealed.keyID).Scan(&actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrConflict
	}
	if err != nil {
		return 0, fmt.Errorf("create tool update action: %w", err)
	}
	return actionID, nil
}
