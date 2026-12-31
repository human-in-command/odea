package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (r *UIRepo) AcceptDelegatedFreeToolTx(
	ctx context.Context,
	params uiports.DelegatedFreeToolTxParams,
	decide uiports.DelegatedFreeToolDecider,
) (uiports.DelegatedFreeToolWriteResult, error) {
	var result uiports.DelegatedFreeToolWriteResult
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		delegations, err := loadLockedAgentDelegations(txCtx, querier, params.AgentID, domain.DecisionDelegationAcceptFreeTool)
		if err != nil {
			return err
		}
		state, err := loadDelegatedFreeToolState(txCtx, querier, params.OwnerUserID, params.MachineName, params.Tool, delegations)
		if err != nil {
			return err
		}
		chosen, err := decide(state)
		if err != nil {
			return err
		}
		if err := r.UpsertInventoryChoice(txCtx, state.MachineID, "tool", params.Tool, "confirmed", params.Now, params.DecidedBy); err != nil {
			return err
		}
		if err := insertDelegationUseAuditLog(txCtx, querier, params, chosen.ID); err != nil {
			return err
		}
		result = uiports.DelegatedFreeToolWriteResult{
			MachineID:    state.MachineID,
			MachineName:  state.MachineName,
			Tool:         params.Tool,
			DecidedBy:    params.DecidedBy,
			DecidedAt:    params.Now.UTC(),
			DelegationID: chosen.ID,
		}
		return nil
	})
	return result, err
}

func loadLockedAgentDelegations(
	ctx context.Context,
	querier Querier,
	agentID int64,
	kind domain.DecisionDelegationKind,
) ([]domain.DecisionDelegation, error) {
	rows, err := querier.Query(ctx, `
		SELECT id, owner_user_id, agent_id, kind, expires_at, granted_at, updated_at, withdrawn_at
		FROM decision_delegations
		WHERE agent_id = $1 AND kind = $2
		ORDER BY id ASC
		FOR UPDATE
	`, agentID, string(kind))
	if err != nil {
		return nil, fmt.Errorf("lock agent delegations: %w", err)
	}
	defer rows.Close()

	delegations := make([]domain.DecisionDelegation, 0)
	ids := make([]int64, 0)
	for rows.Next() {
		var (
			item    domain.DecisionDelegation
			rawKind string
		)
		if err := rows.Scan(
			&item.ID,
			&item.OwnerUserID,
			&item.AgentID,
			&rawKind,
			&item.ExpiresAt,
			&item.GrantedAt,
			&item.UpdatedAt,
			&item.WithdrawnAt,
		); err != nil {
			return nil, fmt.Errorf("scan locked delegation: %w", err)
		}
		item.Kind = domain.DecisionDelegationKind(rawKind)
		delegations = append(delegations, item)
		ids = append(ids, item.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate locked delegations: %w", err)
	}
	if len(ids) == 0 {
		return delegations, nil
	}
	machRows, err := querier.Query(ctx, `
		SELECT delegation_id, machine_id
		FROM decision_delegation_machines
		WHERE delegation_id = ANY($1::bigint[])
		ORDER BY delegation_id ASC, machine_id ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("load locked delegation machines: %w", err)
	}
	defer machRows.Close()

	byDelegation := make(map[int64][]int64, len(ids))
	for machRows.Next() {
		var delegationID, machineID int64
		if err := machRows.Scan(&delegationID, &machineID); err != nil {
			return nil, fmt.Errorf("scan locked delegation machine: %w", err)
		}
		byDelegation[delegationID] = append(byDelegation[delegationID], machineID)
	}
	if err := machRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate locked delegation machines: %w", err)
	}
	for idx := range delegations {
		delegations[idx].MachineIDs = byDelegation[delegations[idx].ID]
	}
	return delegations, nil
}

func loadDelegatedFreeToolState(
	ctx context.Context,
	querier Querier,
	ownerUserID int64,
	machineName, toolName string,
	delegations []domain.DecisionDelegation,
) (uiports.DelegatedFreeToolContext, error) {
	state := uiports.DelegatedFreeToolContext{
		MachineName: machineName,
		Delegations: delegations,
	}
	var retiredAt *time.Time
	err := querier.QueryRow(ctx, `
		SELECT id, owner_user_id, name, retired_at
		FROM machines
		WHERE owner_user_id = $1 AND name = $2
		  AND kind = 'machine' AND NOT is_operator AND NOT is_interface
		FOR UPDATE
	`, ownerUserID, machineName).Scan(&state.MachineID, &state.MachineOwnerUserID, &state.MachineName, &retiredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return uiports.DelegatedFreeToolContext{}, fmt.Errorf("lock target machine %q: %w", machineName, err)
	}
	state.MachineRetired = retiredAt != nil
	if state.MachineRetired {
		return state, nil
	}
	var (
		installationID int64
		rawCaps        []byte
	)
	instErr := querier.QueryRow(ctx, `
		SELECT id, capabilities
		FROM installations
		WHERE machine_id = $1 AND tool = $2
	`, state.MachineID, toolName).Scan(&installationID, &rawCaps)
	if instErr != nil && !errors.Is(instErr, pgx.ErrNoRows) {
		return uiports.DelegatedFreeToolContext{}, fmt.Errorf("load installation %q on %q: %w", toolName, state.MachineName, instErr)
	}
	isAbsent := false
	if instErr == nil {
		decl := domain.ReadCapabilitiesObject(rawCaps)
		isAbsent = decl != nil && strings.TrimSpace(string(decl.State)) == "absent"
		state.ToolInstalled = !isAbsent
	}
	var chosenState string
	choiceErr := querier.QueryRow(ctx, `
		SELECT state
		FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'tool' AND key = $2
	`, state.MachineID, toolName).Scan(&chosenState)
	if choiceErr != nil && !errors.Is(choiceErr, pgx.ErrNoRows) {
		return uiports.DelegatedFreeToolContext{}, fmt.Errorf("load tool choice %q on %q: %w", toolName, state.MachineName, choiceErr)
	}
	switch {
	case choiceErr == nil && (chosenState == "excluded" || chosenState == "removed" || chosenState == "confirmed"):
		state.ToolState = chosenState
	case state.ToolInstalled:
		state.ToolState = "detected"
	default:
		state.ToolState = "absent"
	}
	if installationID <= 0 {
		return state, nil
	}
	accounts, err := loadDelegatedToolAccounts(ctx, querier, installationID, ownerUserID)
	if err != nil {
		return uiports.DelegatedFreeToolContext{}, err
	}
	state.Accounts = accounts
	return state, nil
}

func loadDelegatedToolAccounts(
	ctx context.Context,
	querier Querier,
	installationID, ownerUserID int64,
) ([]domain.DelegatedToolAccount, error) {
	rows, err := querier.Query(ctx, `
		SELECT ta.id, ta.provider, ta.label, ta.type,
		       COALESCE(ta.billing_tier, ''), COALESCE(ta.billing_tier_override, ''), COALESCE(ta.at_zero, '')
		FROM installation_accounts ia
		JOIN tool_accounts ta ON ta.id = ia.tool_account_id
		WHERE ia.installation_id = $1
		  AND ta.owner_user_id = $2
		  AND ta.ended_at IS NULL
		ORDER BY ia.is_default DESC, ta.id ASC
	`, installationID, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("load installation accounts for installation %d: %w", installationID, err)
	}
	defer rows.Close()

	accounts := make([]domain.DelegatedToolAccount, 0)
	accountIDs := make([]int64, 0)
	for rows.Next() {
		var (
			account     domain.DelegatedToolAccount
			rawTier     string
			rawOverride string
		)
		if err := rows.Scan(
			&account.ID,
			&account.Provider,
			&account.Label,
			&account.Type,
			&rawTier,
			&rawOverride,
			&account.AtZero,
		); err != nil {
			return nil, fmt.Errorf("scan installation account: %w", err)
		}
		account.BillingTier = domain.BillingTier(rawTier)
		account.BillingTierOverride = domain.BillingTier(rawOverride)
		accounts = append(accounts, account)
		accountIDs = append(accountIDs, account.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation accounts: %w", err)
	}
	allowancesByID, err := loadAllowancesByAccountIDs(ctx, querier, accountIDs)
	if err != nil {
		return nil, err
	}
	for idx := range accounts {
		accounts[idx].Allowances = allowancesByID[accounts[idx].ID]
	}
	return accounts, nil
}

func insertDelegationUseAuditLog(
	ctx context.Context,
	querier Querier,
	params uiports.DelegatedFreeToolTxParams,
	delegationID int64,
) error {
	rawDetails, err := json.Marshal(delegationUseAuditDetails{
		Machine:      params.MachineName,
		Tool:         params.Tool,
		DelegationID: delegationID,
		DecidedBy:    params.DecidedBy,
	})
	if err != nil {
		return fmt.Errorf("marshal delegation use audit details: %w", err)
	}
	_, err = querier.Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_agent_id, actor_session_id, on_behalf_of_user_id, action, object_type, object_id, details)
		VALUES ($1, 'agent', $2, $3, $4, 'decision_delegation.use', 'decision_delegation', $5, $6)
	`, params.Now, params.AgentID, params.SessionID, params.OwnerUserID, delegationID, rawDetails)
	if err != nil {
		return fmt.Errorf("audit decision_delegation.use: %w", err)
	}
	return nil
}
