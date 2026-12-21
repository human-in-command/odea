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

var _ machinesports.RepoApprovals = (*MachineRepo)(nil)
var _ machinesports.RepoInventory = (*MachineRepo)(nil)
var _ machinesports.RepoProposals = (*MachineRepo)(nil)

// GetMachineOwnerUserID returns the owner_user_id for a machine, or domain.ErrNotFound.
func (r *MachineRepo) GetMachineOwnerUserID(ctx context.Context, machineID int64) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ownerUserID int64
	err := q.QueryRow(ctx, `SELECT owner_user_id FROM machines WHERE id = $1`, machineID).Scan(&ownerUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get machine owner user id: %w", err)
	}
	return ownerUserID, nil
}

// FindActiveMachineForApproval resolves an active non-retired machine target by
// (ownerUserID, machineName), by machineName alone, or by fallbackMachineID.
func (r *MachineRepo) FindActiveMachineForApproval(
	ctx context.Context,
	ownerUserID int64,
	machineName string,
	fallbackMachineID int64,
) (machinesports.MachineOwnerTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var target machinesports.MachineOwnerTarget
	var err error
	switch {
	case machineName != "" && ownerUserID > 0:
		target.MachineName = machineName
		err = q.QueryRow(ctx, `
			SELECT id, owner_user_id
			FROM machines
			WHERE owner_user_id = $1 AND name = $2 AND retired_at IS NULL
			LIMIT 1
		`, ownerUserID, machineName).Scan(&target.MachineID, &target.OwnerUserID)
	case machineName != "":
		target.MachineName = machineName
		err = q.QueryRow(ctx, `
			SELECT id, owner_user_id
			FROM machines
			WHERE name = $1 AND retired_at IS NULL
			ORDER BY id ASC
			LIMIT 1
		`, machineName).Scan(&target.MachineID, &target.OwnerUserID)
	case fallbackMachineID > 0:
		err = q.QueryRow(ctx, `
			SELECT id, name, owner_user_id
			FROM machines
			WHERE id = $1 AND retired_at IS NULL
		`, fallbackMachineID).Scan(&target.MachineID, &target.MachineName, &target.OwnerUserID)
	default:
		return machinesports.MachineOwnerTarget{}, domain.ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return machinesports.MachineOwnerTarget{}, domain.ErrNotFound
	}
	if err != nil {
		return machinesports.MachineOwnerTarget{}, fmt.Errorf("find active machine for approval: %w", err)
	}
	return target, nil
}

// GetRepositoryInventoryChoiceState returns the state of a repository choice for a machine.
func (r *MachineRepo) GetRepositoryInventoryChoiceState(ctx context.Context, machineID int64, canonicalKey string) (string, error) {
	q := QuerierFromContext(ctx, r.pool)
	var state string
	err := q.QueryRow(ctx, `
		SELECT state
		FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'repository' AND key = $2
	`, machineID, canonicalKey).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get repository inventory choice state: %w", err)
	}
	return state, nil
}

// ListIgnoredRepoKeysForMachine returns all ignored repository keys for a machine.
func (r *MachineRepo) ListIgnoredRepoKeysForMachine(ctx context.Context, machineID int64) ([]string, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `SELECT key FROM ignored_repositories WHERE machine_id = $1`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list ignored repo keys for machine: %w", err)
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan ignored repo key: %w", err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ignored repo keys: %w", err)
	}
	return keys, nil
}

// FindInstallationForRepoApproval finds the matching tool installation on a machine,
// falling back to the earliest installation on that machine if no tool matches.
func (r *MachineRepo) FindInstallationForRepoApproval(ctx context.Context, machineID int64, tool string) (machinesports.MachineInstallationCapsRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	row := machinesports.MachineInstallationCapsRow{MachineID: machineID}
	var err error
	if tool != "" {
		err = q.QueryRow(ctx, `
			SELECT id, capabilities
			FROM installations
			WHERE machine_id = $1 AND lower(tool) = lower($2)
			LIMIT 1
		`, machineID, tool).Scan(&row.ID, &row.Capabilities)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return machinesports.MachineInstallationCapsRow{}, fmt.Errorf("find installation by tool: %w", err)
		}
	}
	if err != nil || row.ID == 0 {
		err = q.QueryRow(ctx, `
			SELECT id, capabilities
			FROM installations
			WHERE machine_id = $1
			ORDER BY id ASC
			LIMIT 1
		`, machineID).Scan(&row.ID, &row.Capabilities)
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.ID == 0) {
		return machinesports.MachineInstallationCapsRow{}, domain.ErrNotFound
	}
	if err != nil {
		return machinesports.MachineInstallationCapsRow{}, fmt.Errorf("find fallback installation: %w", err)
	}
	return row, nil
}

// UpdateInstallationCapabilities updates the JSONB capabilities payload for an installation.
func (r *MachineRepo) UpdateInstallationCapabilities(ctx context.Context, installationID int64, rawCaps []byte) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `UPDATE installations SET capabilities = $1 WHERE id = $2`, rawCaps, installationID); err != nil {
		return fmt.Errorf("update installation capabilities: %w", err)
	}
	return nil
}

// ListOwnedActiveMachineNames lists IDs and names of active non-retired machines owned by ownerUserID.
func (r *MachineRepo) ListOwnedActiveMachineNames(ctx context.Context, ownerUserID int64) ([]machinesports.OwnedMachineNameRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, name
		FROM machines
		WHERE owner_user_id = $1 AND retired_at IS NULL
		ORDER BY name ASC, id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list owned active machine names: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OwnedMachineNameRow
	for rows.Next() {
		var row machinesports.OwnedMachineNameRow
		if err := rows.Scan(&row.ID, &row.Name); err != nil {
			return nil, fmt.Errorf("scan owned active machine name: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owned active machine names: %w", err)
	}
	return out, nil
}

// ListInventoryChoicesForMachines returns inventory_choices with decided_at for the given machines.
func (r *MachineRepo) ListInventoryChoicesForMachines(ctx context.Context, machineIDs []int64) ([]machinesports.RepoApprovalInventoryChoiceRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT machine_id, kind, key, state, decided_at, requested_at, requested_name
		FROM inventory_choices
		WHERE machine_id = ANY($1::bigint[])
		ORDER BY decided_at, id
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list inventory choices for machines: %w", err)
	}
	defer rows.Close()

	var out []machinesports.RepoApprovalInventoryChoiceRow
	for rows.Next() {
		var row machinesports.RepoApprovalInventoryChoiceRow
		if err := rows.Scan(&row.MachineID, &row.Kind, &row.Key, &row.State, &row.DecidedAt, &row.RequestedAt, &row.RequestedName); err != nil {
			return nil, fmt.Errorf("scan inventory choice for approval: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate inventory choices for approval: %w", err)
	}
	return out, nil
}

// ListIgnoredReposForMachines returns ignored_repositories rows for the given machines.
func (r *MachineRepo) ListIgnoredReposForMachines(ctx context.Context, machineIDs []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT machine_id, key
		FROM ignored_repositories
		WHERE machine_id = ANY($1::bigint[])
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list ignored repos for machines: %w", err)
	}
	defer rows.Close()

	var out []machinesports.MachineIgnoredRepoRow
	for rows.Next() {
		var row machinesports.MachineIgnoredRepoRow
		if err := rows.Scan(&row.MachineID, &row.Key); err != nil {
			return nil, fmt.Errorf("scan ignored repo for approval: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ignored repos for approval: %w", err)
	}
	return out, nil
}

// ListInstallationsCapsForMachines returns installation tool and capabilities rows for the given machines.
func (r *MachineRepo) ListInstallationsCapsForMachines(ctx context.Context, machineIDs []int64) ([]machinesports.MachineInstallationCapsRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT machine_id, tool, capabilities, measured_at
		FROM installations
		WHERE machine_id = ANY($1::bigint[])
		ORDER BY tool ASC
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list installations caps for machines: %w", err)
	}
	defer rows.Close()

	var out []machinesports.MachineInstallationCapsRow
	for rows.Next() {
		var row machinesports.MachineInstallationCapsRow
		if err := rows.Scan(&row.MachineID, &row.Tool, &row.Capabilities, &row.MeasuredAt); err != nil {
			return nil, fmt.Errorf("scan installation caps for approval: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation caps for approval: %w", err)
	}
	return out, nil
}

// IsLiaisonSession reports whether sessionID is bound to an availability as a liaison session.
func (r *MachineRepo) IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error) {
	if sessionID <= 0 {
		return false, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM availabilities WHERE liaison_session_id = $1
		)
	`, sessionID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check liaison session %d: %w", sessionID, err)
	}
	return exists, nil
}

// FindMachineByOwnerAndNameForProposal loads an owned machine (including retired_at) by name.
func (r *MachineRepo) FindMachineByOwnerAndNameForProposal(ctx context.Context, ownerUserID int64, machineName string) (machinesports.ProposalMachineTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var target machinesports.ProposalMachineTarget
	err := q.QueryRow(ctx, `
		SELECT id, name, owner_user_id, kind, is_operator, is_interface, retired_at
		FROM machines
		WHERE owner_user_id = $1 AND name = $2
	`, ownerUserID, machineName).Scan(
		&target.MachineID, &target.MachineName, &target.OwnerUserID,
		&target.Kind, &target.IsOperator, &target.IsInterface, &target.RetiredAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return machinesports.ProposalMachineTarget{}, domain.ErrNotFound
	}
	if err != nil {
		return machinesports.ProposalMachineTarget{}, fmt.Errorf("find machine for proposal: %w", err)
	}
	return target, nil
}

// UpsertProposedRepositoryChoice records a pending repository proposal ('detected')
// without overwriting an existing 'confirmed' or 'excluded' choice, and clears
// any matching ignored_repositories row in the same transaction.
func (r *MachineRepo) UpsertProposedRepositoryChoice(
	ctx context.Context,
	machineID int64,
	canonicalKey string,
	requestedName *string,
	now time.Time,
	decidedBy string,
) (machinesports.ProposedRepoUpsertResult, error) {
	var res machinesports.ProposedRepoUpsertResult
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var reqNameParam any
		if requestedName != nil && *requestedName != "" {
			reqNameParam = *requestedName
		}
		err := q.QueryRow(txCtx, `
			INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_at, requested_name)
			VALUES ($1, 'repository', $2, 'detected', $3, $4, $3, $5)
			ON CONFLICT (machine_id, kind, key) DO UPDATE
			SET state = 'detected',
			    decided_at = EXCLUDED.decided_at,
			    decided_by = EXCLUDED.decided_by,
			    requested_at = EXCLUDED.requested_at,
			    requested_name = COALESCE(EXCLUDED.requested_name, inventory_choices.requested_name)
			WHERE inventory_choices.state = 'detected'
			RETURNING state, requested_at, requested_name
		`, machineID, canonicalKey, now, decidedBy, reqNameParam).Scan(&res.State, &res.RequestedAt, &res.RequestedName)
		if errors.Is(err, pgx.ErrNoRows) {
			err = q.QueryRow(txCtx, `
				SELECT state, requested_at, requested_name
				FROM inventory_choices
				WHERE machine_id = $1 AND kind = 'repository' AND key = $2
			`, machineID, canonicalKey).Scan(&res.State, &res.RequestedAt, &res.RequestedName)
			if err != nil {
				return fmt.Errorf("reload conflicted repository choice: %w", err)
			}
			res.Updated = false
			return nil
		}
		if err != nil {
			return fmt.Errorf("upsert proposed repository choice: %w", err)
		}
		res.Updated = true
		return deleteIgnoredRepositorySpellings(txCtx, q, machineID, canonicalKey)
	})
	if err != nil {
		return machinesports.ProposedRepoUpsertResult{}, err
	}
	return res, nil
}
