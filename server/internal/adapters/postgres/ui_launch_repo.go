package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UILaunchRepository = (*UIRepo)(nil)

// ListLaunchInventoryChoices returns tool and repository inventory choices on
// active machines owned by userID.
func launchInventoryChoicesSQL(ownerParam string) string {
	return `
		SELECT ic.machine_id, ic.kind, ic.key, ic.state
		FROM inventory_choices ic
		JOIN machines m ON m.id = ic.machine_id
		WHERE m.owner_user_id = ` + ownerParam + ` AND m.retired_at IS NULL
		  AND ic.kind IN ('tool', 'repository')`
}

func (r *UIRepo) ListLaunchInventoryChoices(ctx context.Context, userID int64) ([]uiports.LaunchInventoryChoice, error) {
	rows, err := r.q(ctx).Query(ctx, launchInventoryChoicesSQL("$1")+`
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query launch inventory choices: %w", err)
	}
	defer rows.Close()

	choices := make([]uiports.LaunchInventoryChoice, 0)
	for rows.Next() {
		var c uiports.LaunchInventoryChoice
		if err := rows.Scan(&c.MachineID, &c.Kind, &c.Key, &c.State); err != nil {
			return nil, fmt.Errorf("scan launch inventory choice: %w", err)
		}
		choices = append(choices, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate launch inventory choices: %w", err)
	}
	return choices, nil
}

// ListSuspensionMarks returns the accounts of userID with the suspension the human
// decided for each, and nothing else of them.
func (r *UIRepo) ListSuspensionMarks(ctx context.Context, userID int64) ([]domain.ToolAccount, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT ta.id, ta.provider,
		       COALESCE(tac.state = 'confirmed', FALSE), COALESCE(tac.state = 'excluded', FALSE)
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'suspended'
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query suspension marks: %w", err)
	}
	defer rows.Close()

	var accounts []domain.ToolAccount
	for rows.Next() {
		var acc domain.ToolAccount
		if err := rows.Scan(&acc.ID, &acc.Provider, &acc.Suspended, &acc.Resumed); err != nil {
			return nil, fmt.Errorf("scan suspension mark: %w", err)
		}
		accounts = append(accounts, acc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate suspension marks: %w", err)
	}
	return accounts, nil
}

// UserHasAnyThread reports whether the user owns a thread or participates
// in one through one of their agents, open or closed (#1039).
func (r *UIRepo) UserHasAnyThread(ctx context.Context, userID int64) (bool, error) {
	var has bool
	err := r.q(ctx).QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM threads t WHERE t.owner_user_id = $1)
		    OR EXISTS(
		        SELECT 1
		        FROM thread_participants tp
		        JOIN agents a ON a.id = tp.agent_id
		        WHERE a.user_id = $1
		    )
	`, userID).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("check user threads: %w", err)
	}
	return has, nil
}

// ListLaunchMachines returns the user's active machines with their latest
// connector activity (installations measured_at, tokens last_used_at) and
// declared installation count (#1039).
func (r *UIRepo) ListLaunchMachines(ctx context.Context, userID int64) ([]uiports.LaunchMachineRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.id, m.name, m.kind,
		       `+connectorLastSeenSQL+`,
		       (SELECT COUNT(*) FROM installations i WHERE i.machine_id = m.id)
		FROM machines m
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY m.name ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query launch machines: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.LaunchMachineRow, 0)
	for rows.Next() {
		var row uiports.LaunchMachineRow
		if err := rows.Scan(&row.MachineID, &row.Name, &row.Kind, &row.LastActivityAt, &row.Installations); err != nil {
			return nil, fmt.Errorf("scan launch machine: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate launch machines: %w", err)
	}
	return out, nil
}

// ListLaunchInstallations returns active-machine installations and their
// linked tool-account providers (including multi-account installation_accounts)
// for userID.
func (r *UIRepo) ListLaunchInstallations(ctx context.Context, userID int64) ([]uiports.LaunchInstallationRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.id, m.name, i.id, i.tool, i.version, prim.tool_account_id,
		       i.capabilities, i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts, i.measured_at,
		       COALESCE(lower(prim.provider), ''), COALESCE(prim.label, '')
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		LEFT JOIN LATERAL (
			SELECT ia.tool_account_id, ta.provider, ta.label
			FROM installation_accounts ia
			JOIN tool_accounts ta ON ta.id = ia.tool_account_id
			WHERE ia.installation_id = i.id AND ta.ended_at IS NULL
			ORDER BY ia.is_default DESC, ia.tool_account_id ASC
			LIMIT 1
		) prim ON TRUE
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY m.name ASC, i.tool ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query launch offers: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.LaunchInstallationRow, 0)
	instIDs := make([]int64, 0)
	for rows.Next() {
		var (
			row          uiports.LaunchInstallationRow
			consentKind  *string
			consentState *string
		)
		if err := rows.Scan(
			&row.Installation.MachineID,
			&row.Installation.MachineName,
			&row.Installation.ID,
			&row.Installation.Tool,
			&row.Version,
			&row.Installation.ToolAccountID,
			&row.Installation.Capabilities,
			&consentKind,
			&consentState,
			&row.Installation.ParallelAccounts,
			&row.Installation.MeasuredAt,
			&row.AccountProvider,
			&row.AccountLabel,
		); err != nil {
			return nil, fmt.Errorf("scan launch offer: %w", err)
		}
		row.Installation.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
		instIDs = append(instIDs, row.Installation.ID)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate launch offers: %w", err)
	}
	if len(instIDs) == 0 {
		return out, nil
	}
	accRows, err := r.q(ctx).Query(ctx, `
		SELECT ia.installation_id, ia.tool_account_id, ia.is_default, ta.provider, COALESCE(ta.label, ''), ia.models
		FROM installation_accounts ia
		JOIN tool_accounts ta ON ta.id = ia.tool_account_id
		WHERE ia.installation_id = ANY($1::bigint[]) AND ta.ended_at IS NULL
		ORDER BY ia.installation_id ASC, ia.is_default DESC, ia.tool_account_id ASC
	`, instIDs)
	if err != nil {
		return nil, fmt.Errorf("query launch installation accounts: %w", err)
	}
	defer accRows.Close()
	byInst := make(map[int64][]domain.InstallationAccount, len(instIDs))
	for accRows.Next() {
		var ia domain.InstallationAccount
		if err := accRows.Scan(&ia.InstallationID, &ia.ToolAccountID, &ia.IsDefault, &ia.Provider, &ia.Label, &ia.Models); err != nil {
			return nil, fmt.Errorf("scan launch installation account: %w", err)
		}
		byInst[ia.InstallationID] = append(byInst[ia.InstallationID], ia)
	}
	if err := accRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate launch installation accounts: %w", err)
	}
	for i := range out {
		accs := byInst[out[i].Installation.ID]
		if len(accs) == 0 {
			continue
		}
		hasDefault := false
		for _, ia := range accs {
			if ia.IsDefault {
				hasDefault = true
				break
			}
		}
		if !hasDefault {
			accs[0].IsDefault = true
		}
		out[i].Installation.Accounts = accs
	}
	return out, nil
}
