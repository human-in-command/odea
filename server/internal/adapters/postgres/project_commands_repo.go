package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.ProjectCommands = (*MachineRepo)(nil)

func projectCommandsScope(ownerUserID int64) domain.ContentScope {
	return domain.OwnerContentScope("project_command_sets", "commands", ownerUserID)
}

func (r *MachineRepo) LockMachineForProjectCommands(ctx context.Context, machineID int64) (int64, error) {
	var ownerUserID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT owner_user_id FROM machines
		WHERE id = $1 AND retired_at IS NULL AND owner_user_id IS NOT NULL
		FOR NO KEY UPDATE
	`, machineID).Scan(&ownerUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock machine %d for project commands: %w", machineID, err)
	}
	return ownerUserID, nil
}

func (r *MachineRepo) ListProjectCommandSets(ctx context.Context, machineID int64) ([]domain.ProjectCommandSet, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, machine_id, owner_user_id, project, folder, fingerprint, commands, content_key_id,
		       lapsed, approved_at, COALESCE(approved_by, ''), seen_at
		FROM project_command_sets
		WHERE machine_id = $1
		ORDER BY project, folder
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list project command sets: %w", err)
	}
	defer rows.Close()
	sets := []domain.ProjectCommandSet{}
	for rows.Next() {
		var set domain.ProjectCommandSet
		var stored string
		var keyID *string
		if err := rows.Scan(&set.ID, &set.MachineID, &set.OwnerUserID, &set.Project, &set.Folder, &set.Fingerprint,
			&stored, &keyID, &set.Lapsed, &set.ApprovedAt, &set.ApprovedBy, &set.SeenAt); err != nil {
			return nil, fmt.Errorf("scan project command set: %w", err)
		}
		plain, err := r.crypto.readContentText(projectCommandsScope(set.OwnerUserID), keyID, stored)
		if err != nil {
			return nil, fmt.Errorf("open project_command_sets.commands %d: %w", set.ID, err)
		}
		if err := json.Unmarshal([]byte(plain), &set.Commands); err != nil {
			return nil, fmt.Errorf("decode project_command_sets.commands %d: %w", set.ID, err)
		}
		sets = append(sets, set)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project command sets: %w", err)
	}
	return sets, nil
}

func (r *MachineRepo) CountUnapprovedProjectCommands(ctx context.Context, ownerUserID int64) (map[int64]int, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT machine_id, count(DISTINCT (project, fingerprint))
		FROM project_command_sets
		WHERE owner_user_id = $1 AND approved_at IS NULL
		GROUP BY machine_id
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("count unapproved project commands: %w", err)
	}
	defer rows.Close()
	counts := map[int64]int{}
	for rows.Next() {
		var machineID int64
		var count int
		if err := rows.Scan(&machineID, &count); err != nil {
			return nil, fmt.Errorf("scan unapproved project commands: %w", err)
		}
		counts[machineID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate unapproved project commands: %w", err)
	}
	return counts, nil
}

func (r *MachineRepo) SaveProjectCommandSet(ctx context.Context, set domain.ProjectCommandSet) (int64, error) {
	encoded, err := json.Marshal(set.Commands)
	if err != nil {
		return 0, fmt.Errorf("encode project commands: %w", err)
	}
	stored, keyID, err := r.crypto.sealContentText(projectCommandsScope(set.OwnerUserID), string(encoded))
	if err != nil {
		return 0, fmt.Errorf("seal project_command_sets.commands: %w", err)
	}
	var setID int64
	err = QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO project_command_sets (machine_id, owner_user_id, project, folder, fingerprint, commands,
			content_key_id, lapsed, approved_at, approved_by, seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), $11)
		ON CONFLICT (machine_id, folder) DO UPDATE SET
			owner_user_id = EXCLUDED.owner_user_id, project = EXCLUDED.project,
			fingerprint = EXCLUDED.fingerprint, commands = EXCLUDED.commands,
			content_key_id = EXCLUDED.content_key_id, lapsed = EXCLUDED.lapsed,
			approved_at = EXCLUDED.approved_at, approved_by = EXCLUDED.approved_by, seen_at = EXCLUDED.seen_at
		RETURNING id
	`, set.MachineID, set.OwnerUserID, set.Project, set.Folder, set.Fingerprint, stored, keyID,
		set.Lapsed, set.ApprovedAt, set.ApprovedBy, set.SeenAt).Scan(&setID)
	if err != nil {
		return 0, fmt.Errorf("save project command set: %w", err)
	}
	return setID, nil
}

func (r *MachineRepo) DeleteProjectCommandSet(ctx context.Context, setID int64) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `DELETE FROM project_command_sets WHERE id = $1`, setID); err != nil {
		return fmt.Errorf("delete project command set %d: %w", setID, err)
	}
	return nil
}
