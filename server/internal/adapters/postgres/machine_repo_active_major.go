package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.ActiveMajors = (*MachineRepo)(nil)

func (r *MachineRepo) GetActiveMajorTarget(ctx context.Context, machineID, ownerUserID int64, tool string) (machinesports.ActiveMajorTarget, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var target machinesports.ActiveMajorTarget
	err := querier.QueryRow(ctx, `
		SELECT id, name
		FROM machines
		WHERE id = $1 AND owner_user_id = $2 AND retired_at IS NULL
		LIMIT 1
	`, machineID, ownerUserID).Scan(&target.MachineID, &target.Machine)
	if errors.Is(err, pgx.ErrNoRows) {
		return target, domain.ErrNotFound
	}
	if err != nil {
		return target, fmt.Errorf("read active major machine %d: %w", machineID, err)
	}
	var (
		instID      int64
		instTool    string
		version     *string
		versionMaj  *string
		compat      *string
		testedMin   *string
		testedMax   *string
		untestedMaj bool
		selected    *string
		selectedBy  *string
		selectedAt  *time.Time
	)
	err = querier.QueryRow(ctx, `
		SELECT id, tool, version, version_major, compat_status,
		       tested_min_version, tested_max_version, untested_major,
		       selected_major, selected_major_by, selected_major_at
		FROM installations
		WHERE machine_id = $1 AND lower(tool) = lower($2)
		LIMIT 1
		FOR UPDATE
	`, machineID, tool).Scan(
		&instID, &instTool, &version, &versionMaj, &compat,
		&testedMin, &testedMax, &untestedMaj, &selected, &selectedBy, &selectedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return target, nil
	}
	if err != nil {
		return target, fmt.Errorf("lock installation %q on machine %d: %w", tool, machineID, err)
	}
	inst := domain.Installation{
		ID:              instID,
		MachineID:       target.MachineID,
		MachineName:     target.Machine,
		Tool:            instTool,
		UntestedMajor:   untestedMaj,
		SelectedMajorAt: selectedAt,
	}
	if version != nil {
		inst.Version = *version
	}
	if versionMaj != nil {
		inst.VersionMajor = *versionMaj
	}
	if compat != nil {
		inst.CompatStatus = *compat
	}
	if testedMin != nil {
		inst.TestedMinVersion = *testedMin
	}
	if testedMax != nil {
		inst.TestedMaxVersion = *testedMax
	}
	if selected != nil {
		inst.SelectedMajor = *selected
	}
	if selectedBy != nil {
		inst.SelectedMajorBy = *selectedBy
	}
	majorsByInst, err := listInstallationMajorsByIDs(ctx, querier, []int64{inst.ID})
	if err != nil {
		return target, err
	}
	inst.InstalledMajors = majorsByInst[inst.ID]
	target.Installation = inst
	return target, nil
}

func (r *MachineRepo) SetInstallationActiveMajor(
	ctx context.Context,
	installationID int64,
	machineID int64,
	tool string,
	chosen domain.InstalledToolMajor,
	selectedBy string,
	now time.Time,
	recordConfirmation bool,
) error {
	querier := QuerierFromContext(ctx, r.pool)
	if recordConfirmation {
		if _, err := querier.Exec(ctx, `
			INSERT INTO tool_major_confirmations (machine_id, tool, version_major, confirmed_by, confirmed_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (machine_id, tool, version_major) DO NOTHING
		`, machineID, tool, chosen.Major, selectedBy, now); err != nil {
			return fmt.Errorf("record major confirmation for %q on machine %d: %w", tool, machineID, err)
		}
	}
	compat := strings.TrimSpace(chosen.CompatStatus)
	if compat == "" {
		compat = domain.CompatStatusUnknown
	}
	tag, err := querier.Exec(ctx, `
		UPDATE installations
		SET selected_major = $2,
		    selected_major_by = $3,
		    selected_major_at = $4,
		    version = $5,
		    version_major = $2,
		    compat_status = $6,
		    tested_min_version = $7,
		    tested_max_version = $8,
		    untested_major = $9
		WHERE id = $1
	`, installationID, chosen.Major, selectedBy, now,
		nullableText(chosen.Version), compat,
		nullableText(chosen.TestedMinVersion), nullableText(chosen.TestedMaxVersion),
		chosen.UntestedMajor)
	if err != nil {
		return fmt.Errorf("set active major for installation %d: %w", installationID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
