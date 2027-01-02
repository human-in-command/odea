package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.Overview = (*MachineRepo)(nil)
var _ machinesports.OverviewInventory = (*MachineRepo)(nil)
var _ machinesports.OverviewAccounts = (*MachineRepo)(nil)

func (r *MachineRepo) ListOverviewMachines(ctx context.Context, userID int64) ([]machinesports.OverviewMachineRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT m.id, m.name, m.kind, m.system, m.capabilities, m.owner_user_id, u.login, m.launches_elsewhere
		FROM machines m
		JOIN users u ON u.id = m.owner_user_id
		WHERE m.retired_at IS NULL AND m.kind = 'machine' AND NOT m.is_operator
		  AND m.owner_user_id = $1
		ORDER BY m.name ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview machines: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewMachineRow
	for rows.Next() {
		var mr machinesports.OverviewMachineRow
		if err := rows.Scan(&mr.ID, &mr.Name, &mr.Kind, &mr.System, &mr.Capabilities, &mr.OwnerUserID, &mr.OwnerLogin, &mr.LaunchesElsewhere); err != nil {
			return nil, fmt.Errorf("scan overview machine: %w", err)
		}
		out = append(out, mr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview machines: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListMachineInventoryChoices(ctx context.Context, machineIDs []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT machine_id, kind, key, state, decided_at, decided_by, requested_at, requested_name
		FROM inventory_choices
		WHERE machine_id = ANY($1::bigint[])
		ORDER BY decided_at, id
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list machine inventory choices: %w", err)
	}
	defer rows.Close()

	var out []machinesports.MachineInventoryChoiceRow
	for rows.Next() {
		var row machinesports.MachineInventoryChoiceRow
		if err := rows.Scan(&row.MachineID, &row.Kind, &row.Key, &row.State, &row.DecidedAt, &row.DecidedBy, &row.RequestedAt, &row.RequestedName); err != nil {
			return nil, fmt.Errorf("scan machine inventory choice: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine inventory choices: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListMachineIgnoredRepos(ctx context.Context, machineIDs []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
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
		return nil, fmt.Errorf("list machine ignored repos: %w", err)
	}
	defer rows.Close()

	var out []machinesports.MachineIgnoredRepoRow
	for rows.Next() {
		var row machinesports.MachineIgnoredRepoRow
		if err := rows.Scan(&row.MachineID, &row.Key); err != nil {
			return nil, fmt.Errorf("scan machine ignored repo: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine ignored repos: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListOverviewToolAccountChoices(ctx context.Context, userID int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tac.tool_account_id, tac.kind, tac.state
		FROM tool_account_choices tac
		JOIN tool_accounts ta ON ta.id = tac.tool_account_id
		WHERE tac.kind IN ('manual_only', 'suspended', 'auto_pick')
		  AND ta.ended_at IS NULL
		  AND ta.owner_user_id = $1
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview tool account choices: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewToolAccountChoiceRow
	for rows.Next() {
		var row machinesports.OverviewToolAccountChoiceRow
		if err := rows.Scan(&row.ToolAccountID, &row.Kind, &row.State); err != nil {
			return nil, fmt.Errorf("scan overview tool account choice: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview tool account choices: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListOverviewQuotas(ctx context.Context, userID int64) ([]machinesports.OverviewQuotaRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT q.tool_account_id, q.scope, q.window_name, q.utilization,
		       q.resets_at, q.measured_at, q.source, q.reliability, q.machine
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.ended_at IS NULL AND ta.owner_user_id = $1
		ORDER BY q.tool_account_id ASC, q.scope ASC, q.window_name ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview quotas: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewQuotaRow
	for rows.Next() {
		var row machinesports.OverviewQuotaRow
		if err := rows.Scan(
			&row.ToolAccountID, &row.Scope, &row.WindowName, &row.Utilization,
			&row.ResetsAt, &row.MeasuredAt, &row.Source, &row.Reliability, &row.Machine,
		); err != nil {
			return nil, fmt.Errorf("scan overview quota: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview quotas: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListOverviewToolAccountAliases(ctx context.Context, userID int64) ([]machinesports.OverviewAccountAliasRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT taa.tool_account_id, taa.machine, taa.set_at, taa.set_by_user
		FROM tool_account_aliases taa
		JOIN tool_accounts ta ON ta.id = taa.tool_account_id
		WHERE ta.ended_at IS NULL AND ta.owner_user_id = $1
		ORDER BY taa.machine ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview tool account aliases: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewAccountAliasRow
	for rows.Next() {
		var row machinesports.OverviewAccountAliasRow
		if err := rows.Scan(&row.ToolAccountID, &row.Machine, &row.SetAt, &row.SetByUser); err != nil {
			return nil, fmt.Errorf("scan overview tool account alias: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview tool account aliases: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListOverviewToolAccounts(ctx context.Context, userID int64) ([]machinesports.OverviewToolAccountRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, owner_user_id, provider, label, type, billing_tier, COALESCE(billing_tier_override, ''), billing_tier_override_at,
		       COALESCE(preferred_tool, ''), COALESCE(prompt_cache_ttl, ''), key, capabilities, created_at,
		       COALESCE(access_mode, ''), COALESCE(credential_custody, ''), COALESCE(credential_state, ''),
		       COALESCE(unused_credit, ''), COALESCE(at_zero, ''),
		       COALESCE(credit_per_month_usd, 0), COALESCE(to_char(credit_renews_on, 'YYYY-MM-DD'), '')
		FROM tool_accounts
		WHERE ended_at IS NULL AND owner_user_id = $1
		ORDER BY id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview tool accounts: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewToolAccountRow
	for rows.Next() {
		var row machinesports.OverviewToolAccountRow
		if err := rows.Scan(
			&row.ID, &row.OwnerUserID, &row.Provider, &row.Label, &row.Type, &row.BillingTier,
			&row.BillingTierOverride, &row.BillingTierOverrideAt, &row.PreferredTool, &row.PromptCacheTTL,
			&row.Key, &row.Capabilities, &row.CreatedAt,
			&row.AccessMode, &row.CredentialCustody, &row.CredentialState,
			&row.UnusedCredit, &row.AtZero,
			&row.CreditPerMonthUSD, &row.CreditRenewsOn,
		); err != nil {
			return nil, fmt.Errorf("scan overview tool account: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview tool accounts: %w", err)
	}
	return out, nil
}

func (r *MachineRepo) ListMachineConfirmedRoots(ctx context.Context, machineID int64) ([]string, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT key FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'root' AND state = 'confirmed'
		ORDER BY key ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list machine confirmed roots: %w", err)
	}
	defer rows.Close()

	roots := make([]string, 0)
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan machine confirmed root: %w", err)
		}
		roots = append(roots, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine confirmed roots: %w", err)
	}
	return roots, nil
}

func (r *MachineRepo) GetMachineTokenActivity(ctx context.Context, machineID int64) (machinesports.MachineTokenActivityRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var row machinesports.MachineTokenActivityRow
	err := q.QueryRow(ctx, `
		SELECT MAX(last_used_at) FILTER (WHERE revoked_at IS NULL),
		       COUNT(*) > 0 AND COUNT(*) FILTER (WHERE revoked_at IS NULL) = 0
		FROM machine_tokens
		WHERE machine_id = $1
	`, machineID).Scan(&row.LastUsedAt, &row.AccessCut)
	if err != nil {
		return machinesports.MachineTokenActivityRow{}, fmt.Errorf("get machine token activity: %w", err)
	}
	return row, nil
}

func (r *MachineRepo) ListMachineOverviewInstallations(ctx context.Context, machineID int64) ([]machinesports.OverviewInstallationRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT i.id, i.tool, i.version, `+installationPrimaryAccountIDSQL+`, i.capabilities,
		       i.launch_consent_kind, i.launch_consent_state, i.measured_at,
		       i.tested_min_version, i.tested_max_version, i.compat_status,
		       i.available_version, i.available_checked_at,
		       i.version_major, i.untested_major, c.confirmed_by, c.confirmed_at,
		       i.selected_major, i.selected_major_by, i.selected_major_at,
		       m.owner_user_id, u.id, u.state, u.result, u.content_key_id
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		`+installationMajorJoinSQL+`
		LEFT JOIN LATERAL (
			SELECT a.id, a.state, a.result, a.content_key_id
			FROM actions a
			WHERE a.target_installation_id = i.id AND a.type = $2
			ORDER BY a.id DESC
			LIMIT 1
		) u ON TRUE
		WHERE i.machine_id = $1
		ORDER BY i.tool ASC
	`, machineID, domain.ActionTypeHostToolUpdate)
	if err != nil {
		return nil, fmt.Errorf("list machine overview installations: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewInstallationRow
	for rows.Next() {
		var (
			row          machinesports.OverviewInstallationRow
			consentKind  *string
			consentState *string
			ownerUserID  int64
			updateID     *int64
			updateState  *string
			updateResult []byte
			updateKeyID  *string
		)
		if err := rows.Scan(
			&row.ID, &row.Tool, &row.Version, &row.ToolAccountID, &row.Capabilities,
			&consentKind, &consentState,
			&row.MeasuredAt, &row.TestedMinVersion, &row.TestedMaxVersion, &row.CompatStatus,
			&row.AvailableVersion, &row.AvailableCheckedAt,
			&row.VersionMajor, &row.UntestedMajor, &row.MajorConfirmedBy, &row.MajorConfirmedAt,
			&row.SelectedMajor, &row.SelectedMajorBy, &row.SelectedMajorAt,
			&ownerUserID, &updateID, &updateState, &updateResult, &updateKeyID,
		); err != nil {
			return nil, fmt.Errorf("scan machine overview installation: %w", err)
		}
		row.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
		if updateID != nil && updateState != nil {
			result, err := r.crypto.openActionJSON(ownerUserID, "result", updateKeyID, updateResult)
			if err != nil {
				return nil, fmt.Errorf("list machine overview installations: %w", err)
			}
			progress := domain.ReadToolUpdate(*updateID, *updateState, result)
			row.UpdateActionID = &progress.ActionID
			row.UpdateState = string(progress.State)
			row.UpdateCause = string(progress.Cause)
			row.UpdateVersionAfter = progress.VersionAfter
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine overview installations: %w", err)
	}
	if err := r.hydrateOverviewInstallationMajors(ctx, machineID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *MachineRepo) hydrateOverviewInstallationMajors(ctx context.Context, machineID int64, insts []machinesports.OverviewInstallationRow) error {
	if len(insts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(insts))
	for _, inst := range insts {
		ids = append(ids, inst.ID)
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT im.installation_id, im.version_major, im.version, im.compat_status,
		       im.tested_min_version, im.tested_max_version, im.untested_major, im.is_default,
		       c.confirmed_by, c.confirmed_at,
		       COALESCE(sc.active_sessions, 0)
		FROM installation_majors im
		JOIN installations i ON i.id = im.installation_id
		LEFT JOIN tool_major_confirmations c
		  ON c.machine_id = i.machine_id AND c.tool = i.tool AND c.version_major = im.version_major
		LEFT JOIN (
			SELECT COALESCE(s.installation_id, i2.id) AS inst_id,
			       s.tool_version_major,
			       COUNT(*)::int AS active_sessions
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			LEFT JOIN installations i2
			  ON s.installation_id IS NULL AND i2.machine_id = a.machine_id AND lower(i2.tool) = lower(a.agent_type)
			WHERE a.machine_id = $1
			  AND s.ended_at IS NULL
			  AND s.tool_version_major IS NOT NULL
			GROUP BY COALESCE(s.installation_id, i2.id), s.tool_version_major
		) sc ON sc.inst_id = im.installation_id AND sc.tool_version_major = im.version_major
		WHERE im.installation_id = ANY($2::bigint[])
		ORDER BY im.installation_id ASC, im.version_major ASC
	`, machineID, ids)
	if err != nil {
		return fmt.Errorf("list overview installation majors for machine %d: %w", machineID, err)
	}
	defer rows.Close()
	byInst := make(map[int64][]domain.InstalledToolMajor)
	for rows.Next() {
		var (
			instID      int64
			m           domain.InstalledToolMajor
			testedMin   *string
			testedMax   *string
			confirmedBy *string
		)
		if err := rows.Scan(
			&instID, &m.Major, &m.Version, &m.CompatStatus,
			&testedMin, &testedMax, &m.UntestedMajor, &m.IsDefault,
			&confirmedBy, &m.MajorConfirmedAt, &m.ActiveSessions,
		); err != nil {
			return fmt.Errorf("scan overview installation major: %w", err)
		}
		if testedMin != nil {
			m.TestedMinVersion = *testedMin
		}
		if testedMax != nil {
			m.TestedMaxVersion = *testedMax
		}
		if confirmedBy != nil {
			m.MajorConfirmedBy = *confirmedBy
		}
		byInst[instID] = append(byInst[instID], m)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate overview installation majors: %w", err)
	}
	for i := range insts {
		if majors := byInst[insts[i].ID]; len(majors) > 0 {
			insts[i].InstalledMajors = domain.SortInstalledToolMajors(majors)
		}
	}
	return nil
}

func (r *MachineRepo) ListMachineOpenSessions(ctx context.Context, machineID int64, machineName string) ([]machinesports.OverviewMachineSessionRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, s.code, COALESCE(s.role, ''), a.name, a.name || '@' || $2, a.agent_type,
		       COALESCE(s.adapter, a.agent_type), COALESCE(NULLIF(a.repo, ''), 'aucun'),
		       s.started_at, s.last_seen_at, s.wake_mode, s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, ''), s.shell, s.model,
		       s.capabilities, sd.deliverer, sd.heartbeat_at,
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		WHERE a.machine_id = $1 AND s.ended_at IS NULL
		ORDER BY s.id ASC
	`, machineID, machineName)
	if err != nil {
		return nil, fmt.Errorf("list machine open sessions: %w", err)
	}
	defer rows.Close()

	var out []machinesports.OverviewMachineSessionRow
	for rows.Next() {
		var row machinesports.OverviewMachineSessionRow
		if err := rows.Scan(
			&row.SessionID, &row.Code, &row.Role, &row.AgentName, &row.Handle, &row.AgentType,
			&row.Adapter, &row.Repo, &row.StartedAt, &row.LastSeenAt, &row.WakeMode,
			&row.ToolAccountID, &row.AccountProvider, &row.AccountLabel, &row.Shell, &row.Model, &row.Capabilities, &row.Deliverer,
			&row.HeartbeatAt, &row.ContextUsed, &row.ContextMax, &row.Nature,
			&row.MetricState, &row.MetricReason, &row.MeasuredAt, &row.MeasuredFor,
		); err != nil {
			return nil, fmt.Errorf("scan machine open session: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine open sessions: %w", err)
	}
	return out, nil
}
