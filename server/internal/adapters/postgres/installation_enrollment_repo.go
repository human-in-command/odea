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

var _ machinesports.InstallationCodes = (*MachineRepo)(nil)
var _ machinesports.InstallationNameChecks = (*MachineRepo)(nil)
var _ machinesports.InstallationMachines = (*MachineRepo)(nil)
var _ machinesports.InstallationTokens = (*MachineRepo)(nil)

func (r *MachineRepo) GetInstallationCodeByHash(ctx context.Context, codeHash string) (machinesports.InstallationCodeRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	var rec machinesports.InstallationCodeRecord
	err := q.QueryRow(ctx, `
		SELECT owner_user_id, machine_id, created_at, expires_at, used_at
		FROM installation_codes
		WHERE code_hash = $1
	`, codeHash).Scan(&rec.OwnerUserID, &rec.MachineID, &rec.CreatedAt, &rec.ExpiresAt, &rec.UsedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.InstallationCodeRecord{}, domain.ErrNotFound
		}
		return machinesports.InstallationCodeRecord{}, fmt.Errorf("lookup installation code: %w", err)
	}
	return rec, nil
}

func (r *MachineRepo) LockInstallationCodeByHash(ctx context.Context, codeHash string) (machinesports.InstallationCodeRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	var rec machinesports.InstallationCodeRecord
	err := q.QueryRow(ctx, `
		SELECT id, owner_user_id, machine_id, created_at, expires_at, used_at
		FROM installation_codes
		WHERE code_hash = $1
		FOR UPDATE
	`, codeHash).Scan(&rec.ID, &rec.OwnerUserID, &rec.MachineID, &rec.CreatedAt, &rec.ExpiresAt, &rec.UsedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.InstallationCodeRecord{}, domain.ErrNotFound
		}
		return machinesports.InstallationCodeRecord{}, fmt.Errorf("lock installation code: %w", err)
	}
	return rec, nil
}

func (r *MachineRepo) GetBoundMachineReturnInfo(ctx context.Context, machineID int64) (machinesports.InstallationBoundMachine, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := machinesports.InstallationBoundMachine{ID: machineID}
	err := q.QueryRow(ctx, `
		SELECT m.name, m.is_operator, m.retired_at, COALESCE(target.name, '')
		FROM machines m
		LEFT JOIN machines target ON target.id = m.merged_into_machine_id
		WHERE m.id = $1
	`, machineID).Scan(&out.Return.Name, &out.IsOperator, &out.Return.RetiredAt, &out.Return.MergedInto)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.InstallationBoundMachine{}, domain.ErrNotFound
		}
		return machinesports.InstallationBoundMachine{}, fmt.Errorf("lookup bound machine %d: %w", machineID, err)
	}
	out.Name = out.Return.Name
	return out, nil
}

func (r *MachineRepo) IsOwnerOperatorMachineName(ctx context.Context, ownerUserID int64, name string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var isOperator bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM machines WHERE owner_user_id = $1 AND name = $2 AND is_operator)
	`, ownerUserID, name).Scan(&isOperator)
	if err != nil {
		return false, fmt.Errorf("check administration entry %q: %w", name, err)
	}
	return isOperator, nil
}

func (r *MachineRepo) FindRetiredMachineMergedTarget(ctx context.Context, ownerUserID int64, name string) (string, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var mergedInto string
	err := q.QueryRow(ctx, `
		SELECT COALESCE(target.name, '')
		FROM machines m
		LEFT JOIN machines target ON target.id = m.merged_into_machine_id
		WHERE m.owner_user_id = $1 AND m.name = $2 AND m.retired_at IS NOT NULL AND NOT m.is_interface
	`, ownerUserID, name).Scan(&mergedInto)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("check retired machine %q: %w", name, err)
	}
	return mergedInto, true, nil
}

func (r *MachineRepo) CountActiveTokensForOwnerMachineName(ctx context.Context, ownerUserID int64, name string) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var count int
	err := q.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM machines m
		JOIN machine_tokens mt ON mt.machine_id = m.id AND mt.revoked_at IS NULL
		WHERE m.owner_user_id = $1 AND m.name = $2 AND m.retired_at IS NULL
	`, ownerUserID, name).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active tokens for %q: %w", name, err)
	}
	return count, nil
}

func (r *MachineRepo) GetBoundMachineForEnroll(ctx context.Context, machineID int64) (machinesports.InstallationBoundMachine, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out machinesports.InstallationBoundMachine
	err := q.QueryRow(ctx, `
		SELECT id, name, is_interface, is_operator FROM machines WHERE id = $1
	`, machineID).Scan(&out.ID, &out.Name, &out.IsInterface, &out.IsOperator)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.InstallationBoundMachine{}, domain.ErrNotFound
		}
		return machinesports.InstallationBoundMachine{}, fmt.Errorf("lookup bound machine %d: %w", machineID, err)
	}
	return out, nil
}

func (r *MachineRepo) HasInterfaceMachineNameCollision(ctx context.Context, name string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var collision bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM machines
			WHERE is_interface = TRUE AND LOWER(name) = LOWER($1)
		)
	`, name).Scan(&collision)
	if err != nil {
		return false, fmt.Errorf("check interface machine collision for %q: %w", name, err)
	}
	return collision, nil
}

func (r *MachineRepo) FindUnboundMachineForEnroll(ctx context.Context, ownerUserID *int64, name string) (machinesports.InstallationUnboundMachine, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out machinesports.InstallationUnboundMachine
	err := q.QueryRow(ctx, `
		SELECT id, retired_at, is_operator FROM machines
		WHERE owner_user_id = $1 AND name = $2 AND is_interface = FALSE
		ORDER BY (retired_at IS NULL) DESC, id ASC
		LIMIT 1
	`, ownerUserID, name).Scan(&out.ID, &out.RetiredAt, &out.IsOperator)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.InstallationUnboundMachine{}, domain.ErrNotFound
		}
		return machinesports.InstallationUnboundMachine{}, fmt.Errorf("lookup machine %q: %w", name, err)
	}
	return out, nil
}

func (r *MachineRepo) CreateEnrolledMachine(ctx context.Context, ownerUserID *int64, name string, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var machineID int64
	err := q.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, created_at, launches_elsewhere)
		VALUES ($1, $2, 'machine', $3, NOT EXISTS (
			SELECT 1 FROM machines
			WHERE owner_user_id = $1 AND kind = 'machine'
			  AND NOT is_operator AND NOT is_interface AND retired_at IS NULL
		))
		RETURNING id
	`, ownerUserID, name, now).Scan(&machineID)
	if err != nil {
		return 0, fmt.Errorf("create machine %q: %w", name, err)
	}
	return machineID, nil
}

func (r *MachineRepo) RevokeActiveMachineTokensCount(ctx context.Context, machineID int64, revokedBy, reason string, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE machine_tokens
		SET revoked_at = $1, revoked_by = $2, revoked_reason = $3
		WHERE machine_id = $4 AND revoked_at IS NULL
	`, now, revokedBy, reason, machineID)
	if err != nil {
		return 0, fmt.Errorf("revoke previous machine tokens: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *MachineRepo) InsertEnrollmentMachineToken(ctx context.Context, machineID int64, tokenHash string, issuedAt time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var tokenID int64
	err := q.QueryRow(ctx, `
		INSERT INTO machine_tokens (machine_id, token_hash, issued_at, issued_via)
		VALUES ($1, $2, $3, 'enrollment')
		RETURNING id
	`, machineID, tokenHash, issuedAt).Scan(&tokenID)
	if err != nil {
		return 0, fmt.Errorf("insert machine token: %w", err)
	}
	if err := recordMachineLink(ctx, q, machineID); err != nil {
		return 0, err
	}
	return tokenID, nil
}

func (r *MachineRepo) MarkInstallationCodeUsed(ctx context.Context, codeID int64, usedAt time.Time, machineName, usedIP string, tokenID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE installation_codes
		SET used_at = $1, used_machine = $2, used_ip = $3, token_id = $4
		WHERE id = $5
	`, usedAt, machineName, usedIP, tokenID, codeID)
	if err != nil {
		return fmt.Errorf("mark installation code used: %w", err)
	}
	return nil
}

func (r *MachineRepo) GetMachineKindAndInterface(ctx context.Context, machineID int64) (machinesports.ConnectorSelfRevokeMachine, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out machinesports.ConnectorSelfRevokeMachine
	err := q.QueryRow(ctx, `
		SELECT kind, is_interface
		FROM machines
		WHERE id = $1
	`, machineID).Scan(&out.Kind, &out.IsInterface)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return machinesports.ConnectorSelfRevokeMachine{}, domain.ErrNotFound
		}
		return machinesports.ConnectorSelfRevokeMachine{}, fmt.Errorf("lookup connector machine %d: %w", machineID, err)
	}
	return out, nil
}
