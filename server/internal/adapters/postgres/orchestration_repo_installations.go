package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"strings"
)

func (r *OrchestrationRepo) UpsertInstallation(ctx context.Context, inst domain.Installation) (domain.Installation, error) {
	q := QuerierFromContext(ctx, r.pool)
	if len(inst.InstalledMajors) > 0 {
		selected, err := resolveExistingSelectedMajor(ctx, q, inst.MachineID, inst.Tool)
		if err != nil {
			return domain.Installation{}, err
		}
		if active, _, ok := domain.ResolveActiveInstallationMajor(selected, inst.InstalledMajors); ok {
			inst.Version = active.Version
			inst.VersionMajor = active.Major
			inst.CompatStatus = active.CompatStatus
			inst.TestedMinVersion = active.TestedMinVersion
			inst.TestedMaxVersion = active.TestedMaxVersion
			inst.UntestedMajor = active.UntestedMajor
		}
	}
	compat := strings.TrimSpace(inst.CompatStatus)
	if compat == "" {
		compat = domain.CompatStatusUnknown
	}
	var capableIn *bool
	if len(inst.Capabilities) > 0 {
		capableIn = new(domain.CanUpdateTool(inst.Capabilities))
	}
	consentKindIn, consentStateIn := launchConsentColumns(domain.InstallationLaunchConsent(inst))
	parallelIn := inst.ParallelAccounts
	if parallelIn == nil {
		parallelIn = domain.ReadCapabilities(inst.Capabilities).ParallelAccounts
	}
	var (
		out          domain.Installation
		ver          *string
		testedMin    *string
		testedMax    *string
		consentKind  *string
		consentState *string
		available    *string
	)
	err := q.QueryRow(ctx, `
		INSERT INTO installations (
			machine_id, tool, version, capabilities,
			launch_consent_kind, launch_consent_state, parallel_accounts,
			measured_at, tested_min_version, tested_max_version, compat_status,
			available_version, available_checked_at, tool_update_capable,
			version_major, untested_major
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, COALESCE($14::boolean, FALSE), $15, $16)
		ON CONFLICT (machine_id, tool) DO UPDATE
		SET version = EXCLUDED.version,
		    capabilities = COALESCE(EXCLUDED.capabilities, installations.capabilities),
		    launch_consent_kind = EXCLUDED.launch_consent_kind,
		    launch_consent_state = EXCLUDED.launch_consent_state,
		    parallel_accounts = EXCLUDED.parallel_accounts,
		    measured_at = EXCLUDED.measured_at,
		    tested_min_version = EXCLUDED.tested_min_version,
		    tested_max_version = EXCLUDED.tested_max_version,
		    compat_status = EXCLUDED.compat_status,
		    available_version = EXCLUDED.available_version,
		    available_checked_at = EXCLUDED.available_checked_at,
		    tool_update_capable = COALESCE($14::boolean, installations.tool_update_capable),
		    version_major = EXCLUDED.version_major,
		    untested_major = EXCLUDED.untested_major
		RETURNING id, machine_id, tool, version, capabilities,
		          launch_consent_kind, launch_consent_state, parallel_accounts,
		          measured_at, tested_min_version, tested_max_version, compat_status,
		          available_version, available_checked_at
	`, inst.MachineID, inst.Tool, nullableText(inst.Version),
		nullableJSON(inst.Capabilities), consentKindIn, consentStateIn, parallelIn,
		inst.MeasuredAt, nullableText(inst.TestedMinVersion), nullableText(inst.TestedMaxVersion), compat,
		nullableText(inst.AvailableVersion), inst.AvailableCheckedAt, capableIn,
		nullableText(inst.VersionMajor), inst.UntestedMajor).Scan(
		&out.ID, &out.MachineID, &out.Tool, &ver,
		&out.Capabilities, &consentKind, &consentState, &out.ParallelAccounts,
		&out.MeasuredAt, &testedMin, &testedMax, &out.CompatStatus,
		&available, &out.AvailableCheckedAt,
	)
	if err != nil {
		return domain.Installation{}, fmt.Errorf("upsert installation %q on machine %d: %w", inst.Tool, inst.MachineID, err)
	}
	if ver != nil {
		out.Version = *ver
	}
	if available != nil {
		out.AvailableVersion = *available
	}
	if testedMin != nil {
		out.TestedMinVersion = *testedMin
	}
	if testedMax != nil {
		out.TestedMaxVersion = *testedMax
	}
	out.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
	out.MachineName = inst.MachineName
	out.VersionMajor = strings.TrimSpace(inst.VersionMajor)
	out.UntestedMajor = inst.UntestedMajor
	if err := syncInstallationMajors(ctx, q, out.ID, inst); err != nil {
		return domain.Installation{}, err
	}
	out.InstalledMajors = domain.SortInstalledToolMajors(declaredMajorsToStore(inst))
	return out, nil
}

func (r *OrchestrationRepo) ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT i.id, i.machine_id, m.name, i.tool, i.version, `+installationPrimaryAccountIDSQL+`,
		       i.capabilities, i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts,
		       i.measured_at, i.tested_min_version, i.tested_max_version, i.compat_status,
		       i.available_version, i.available_checked_at,
		       i.version_major, i.untested_major, c.confirmed_by, c.confirmed_at,
		       i.selected_major, i.selected_major_by, i.selected_major_at
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		`+installationMajorJoinSQL+`
		WHERE m.owner_user_id = (SELECT owner_user_id FROM machines WHERE id = $1)
		  AND (m.retired_at IS NULL OR m.id = $1)
		ORDER BY i.tool ASC, i.id ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list installations for machine %d: %w", machineID, err)
	}
	defer rows.Close()
	all, err := scanInstallations(rows)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Installation, 0, len(all))
	for _, inst := range domain.ShareSubscriptionModels(all) {
		if inst.MachineID == machineID {
			out = append(out, inst)
		}
	}
	if err := r.hydrateInstallationAccounts(ctx, out); err != nil {
		return nil, err
	}
	if err := r.hydrateInstallationMajors(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *OrchestrationRepo) ListInstallationsByOwner(ctx context.Context, ownerUserID int64) ([]domain.Installation, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT i.id, i.machine_id, m.name, i.tool, i.version, `+installationPrimaryAccountIDSQL+`,
		       i.capabilities, i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts,
		       i.measured_at, i.tested_min_version, i.tested_max_version, i.compat_status,
		       i.available_version, i.available_checked_at,
		       i.version_major, i.untested_major, c.confirmed_by, c.confirmed_at,
		       i.selected_major, i.selected_major_by, i.selected_major_at
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		`+installationMajorJoinSQL+`
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY m.name ASC, i.tool ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list installations for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	all, err := scanInstallations(rows)
	if err != nil {
		return nil, err
	}
	shared := domain.ShareSubscriptionModels(all)
	if err := r.hydrateInstallationAccounts(ctx, shared); err != nil {
		return nil, err
	}
	if err := r.hydrateInstallationMajors(ctx, shared); err != nil {
		return nil, err
	}
	return shared, nil
}

func (r *OrchestrationRepo) hydrateInstallationMajors(ctx context.Context, insts []domain.Installation) error {
	if len(insts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(insts))
	for _, inst := range insts {
		ids = append(ids, inst.ID)
	}
	byInst, err := listInstallationMajorsByIDs(ctx, QuerierFromContext(ctx, r.pool), ids)
	if err != nil {
		return err
	}
	for i := range insts {
		if majors := byInst[insts[i].ID]; len(majors) > 0 {
			insts[i].InstalledMajors = majors
		}
	}
	return nil
}

func (r *OrchestrationRepo) hydrateInstallationAccounts(ctx context.Context, insts []domain.Installation) error {
	if len(insts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(insts))
	for _, inst := range insts {
		ids = append(ids, inst.ID)
	}
	byInst, err := r.ListInstallationAccountsByInstallationIDs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range insts {
		if accs := byInst[insts[i].ID]; len(accs) > 0 {
			insts[i].Accounts = accs
		}
	}
	return nil
}

func (r *OrchestrationRepo) UpsertInstallationAccount(ctx context.Context, ia domain.InstallationAccount) error {
	q := QuerierFromContext(ctx, r.pool)
	if ia.IsDefault {
		if _, err := q.Exec(ctx, `
			UPDATE installation_accounts
			SET is_default = FALSE
			WHERE installation_id = $1 AND tool_account_id <> $2 AND is_default
		`, ia.InstallationID, ia.ToolAccountID); err != nil {
			return fmt.Errorf("clear default installation account for installation %d: %w", ia.InstallationID, err)
		}
	}
	_, err := q.Exec(ctx, `
		INSERT INTO installation_accounts (
			installation_id, tool_account_id, is_default, models, max_slots, available_slots, available, status, warm, measured_at, binding_origin
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, COALESCE(NULLIF($11, ''), 'connector'))
		ON CONFLICT (installation_id, tool_account_id) DO UPDATE
		SET is_default = installation_accounts.is_default OR EXCLUDED.is_default,
		    models = COALESCE(EXCLUDED.models, installation_accounts.models),
		    max_slots = COALESCE(EXCLUDED.max_slots, installation_accounts.max_slots),
		    available_slots = COALESCE(EXCLUDED.available_slots, installation_accounts.available_slots),
		    available = COALESCE(EXCLUDED.available, installation_accounts.available),
		    status = COALESCE(EXCLUDED.status, installation_accounts.status),
		    warm = COALESCE(EXCLUDED.warm, installation_accounts.warm),
		    measured_at = COALESCE(EXCLUDED.measured_at, installation_accounts.measured_at)
	`, ia.InstallationID, ia.ToolAccountID, ia.IsDefault, nullableJSON(ia.Models), ia.MaxSlots, ia.AvailableSlots, ia.Available, nullableText(ia.Status), ia.Warm, ia.MeasuredAt, string(ia.BindingOrigin))
	if err != nil {
		return fmt.Errorf("upsert installation account (%d, %d): %w", ia.InstallationID, ia.ToolAccountID, err)
	}
	if ia.BindingOrigin != domain.BindingOriginOdeaManaged {
		return r.relinkManagedAccounts(ctx, ia.InstallationID)
	}
	return nil
}

func (r *OrchestrationRepo) SyncInstallationAccounts(ctx context.Context, installationID int64, accounts []domain.InstallationAccount) error {
	q := QuerierFromContext(ctx, r.pool)
	if len(accounts) == 0 {
		if _, err := q.Exec(ctx, `DELETE FROM installation_accounts WHERE installation_id = $1 AND binding_origin = 'connector'`, installationID); err != nil {
			return fmt.Errorf("clear installation accounts for installation %d: %w", installationID, err)
		}
		return r.relinkManagedAccounts(ctx, installationID)
	}
	if _, err := q.Exec(ctx, `
		UPDATE installation_accounts
		SET is_default = FALSE
		WHERE installation_id = $1 AND is_default
	`, installationID); err != nil {
		return fmt.Errorf("reset default installation account for installation %d: %w", installationID, err)
	}
	hasDefault := false
	for _, ia := range accounts {
		if ia.IsDefault {
			hasDefault = true
			break
		}
	}
	keepIDs := make([]int64, 0, len(accounts))
	defaultAssigned := false
	for idx, ia := range accounts {
		ia.InstallationID = installationID
		isDefault := ia.IsDefault
		if !hasDefault && idx == 0 {
			isDefault = true
		}
		if isDefault && defaultAssigned {
			isDefault = false
		}
		if isDefault {
			defaultAssigned = true
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO installation_accounts (
				installation_id, tool_account_id, is_default, models, max_slots, available_slots, available, status, warm, measured_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (installation_id, tool_account_id) DO UPDATE
			SET is_default = EXCLUDED.is_default,
			    models = COALESCE(EXCLUDED.models, installation_accounts.models),
			    max_slots = EXCLUDED.max_slots,
			    available_slots = EXCLUDED.available_slots,
			    available = EXCLUDED.available,
			    status = EXCLUDED.status,
			    warm = EXCLUDED.warm,
			    measured_at = EXCLUDED.measured_at
		`, ia.InstallationID, ia.ToolAccountID, isDefault, nullableJSON(ia.Models), ia.MaxSlots, ia.AvailableSlots, ia.Available, nullableText(ia.Status), ia.Warm, ia.MeasuredAt); err != nil {
			return fmt.Errorf("sync installation account (%d, %d): %w", ia.InstallationID, ia.ToolAccountID, err)
		}
		keepIDs = append(keepIDs, ia.ToolAccountID)
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM installation_accounts
		WHERE installation_id = $1 AND binding_origin = 'connector' AND NOT (tool_account_id = ANY($2::bigint[]))
	`, installationID, keepIDs); err != nil {
		return fmt.Errorf("prune installation accounts for installation %d: %w", installationID, err)
	}
	return r.relinkManagedAccounts(ctx, installationID)
}

func (r *OrchestrationRepo) ListInstallationAccountsByInstallationIDs(ctx context.Context, installationIDs []int64) (map[int64][]domain.InstallationAccount, error) {
	out := make(map[int64][]domain.InstallationAccount)
	if len(installationIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT ia.installation_id, ia.tool_account_id, ia.is_default, ia.models, ia.max_slots, ia.available_slots, ia.available, ia.status, ia.warm, ia.measured_at, ia.binding_origin
		FROM installation_accounts ia
		JOIN tool_accounts ta ON ta.id = ia.tool_account_id
		WHERE ia.installation_id = ANY($1::bigint[])
		  AND ta.ended_at IS NULL
		ORDER BY ia.installation_id ASC, ia.is_default DESC, ia.tool_account_id ASC
	`, installationIDs)
	if err != nil {
		return nil, fmt.Errorf("list installation accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			ia     domain.InstallationAccount
			status *string
		)
		if err := rows.Scan(
			&ia.InstallationID, &ia.ToolAccountID, &ia.IsDefault, &ia.Models,
			&ia.MaxSlots, &ia.AvailableSlots, &ia.Available, &status, &ia.Warm, &ia.MeasuredAt, &ia.BindingOrigin,
		); err != nil {
			return nil, fmt.Errorf("scan installation account: %w", err)
		}
		if status != nil {
			ia.Status = *status
		}
		out[ia.InstallationID] = append(out[ia.InstallationID], ia)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation accounts: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) FindInstallationByMachineAndTool(ctx context.Context, machineID int64, tool string) (domain.Installation, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out          domain.Installation
		ver          *string
		testedMin    *string
		testedMax    *string
		consentKind  *string
		consentState *string
		available    *string
		major        *string
		confirmedBy  *string
		selected     *string
		selectedBy   *string
	)
	err := q.QueryRow(ctx, `
		SELECT i.id, i.machine_id, m.name, i.tool, i.version, `+installationPrimaryAccountIDSQL+`,
		       i.capabilities, i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts,
		       i.measured_at, i.tested_min_version, i.tested_max_version, i.compat_status,
		       i.available_version, i.available_checked_at,
		       i.version_major, i.untested_major, c.confirmed_by, c.confirmed_at,
		       i.selected_major, i.selected_major_by, i.selected_major_at
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		`+installationMajorJoinSQL+`
		WHERE i.machine_id = $1 AND lower(i.tool) = lower($2)
		LIMIT 1
	`, machineID, tool).Scan(
		&out.ID, &out.MachineID, &out.MachineName, &out.Tool, &ver, &out.ToolAccountID,
		&out.Capabilities, &consentKind, &consentState, &out.ParallelAccounts,
		&out.MeasuredAt, &testedMin, &testedMax, &out.CompatStatus,
		&available, &out.AvailableCheckedAt,
		&major, &out.UntestedMajor, &confirmedBy, &out.MajorConfirmedAt,
		&selected, &selectedBy, &out.SelectedMajorAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Installation{}, domain.ErrNotFound
		}
		return domain.Installation{}, fmt.Errorf("find installation %q on machine %d: %w", tool, machineID, err)
	}
	if ver != nil {
		out.Version = *ver
	}
	if available != nil {
		out.AvailableVersion = *available
	}
	if testedMin != nil {
		out.TestedMinVersion = *testedMin
	}
	if testedMax != nil {
		out.TestedMaxVersion = *testedMax
	}
	if major != nil {
		out.VersionMajor = *major
	}
	if confirmedBy != nil {
		out.MajorConfirmedBy = *confirmedBy
	}
	if selected != nil {
		out.SelectedMajor = *selected
	}
	if selectedBy != nil {
		out.SelectedMajorBy = *selectedBy
	}
	out.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
	if accs, iaErr := r.ListInstallationAccountsByInstallationIDs(ctx, []int64{out.ID}); iaErr == nil && len(accs[out.ID]) > 0 {
		out.Accounts = accs[out.ID]
	}
	if majors, mErr := listInstallationMajorsByIDs(ctx, q, []int64{out.ID}); mErr == nil && len(majors[out.ID]) > 0 {
		out.InstalledMajors = majors[out.ID]
	}
	return out, nil
}

func scanInstallations(rows pgx.Rows) ([]domain.Installation, error) {
	out := make([]domain.Installation, 0)
	for rows.Next() {
		var (
			inst         domain.Installation
			ver          *string
			testedMin    *string
			testedMax    *string
			consentKind  *string
			consentState *string
			available    *string
			major        *string
			confirmedBy  *string
			selected     *string
			selectedBy   *string
		)
		if err := rows.Scan(
			&inst.ID, &inst.MachineID, &inst.MachineName, &inst.Tool, &ver, &inst.ToolAccountID,
			&inst.Capabilities, &consentKind, &consentState, &inst.ParallelAccounts,
			&inst.MeasuredAt, &testedMin, &testedMax, &inst.CompatStatus,
			&available, &inst.AvailableCheckedAt,
			&major, &inst.UntestedMajor, &confirmedBy, &inst.MajorConfirmedAt,
			&selected, &selectedBy, &inst.SelectedMajorAt,
		); err != nil {
			return nil, fmt.Errorf("scan installation: %w", err)
		}
		if ver != nil {
			inst.Version = *ver
		}
		if available != nil {
			inst.AvailableVersion = *available
		}
		if testedMin != nil {
			inst.TestedMinVersion = *testedMin
		}
		if testedMax != nil {
			inst.TestedMaxVersion = *testedMax
		}
		if major != nil {
			inst.VersionMajor = *major
		}
		if confirmedBy != nil {
			inst.MajorConfirmedBy = *confirmedBy
		}
		if selected != nil {
			inst.SelectedMajor = *selected
		}
		if selectedBy != nil {
			inst.SelectedMajorBy = *selectedBy
		}
		inst.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
		out = append(out, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installations: %w", err)
	}
	return out, nil
}
