package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var (
	_ uiports.DecisionDelegationRepository       = (*UIRepo)(nil)
	_ uiports.DecisionDelegationLookupRepository = (*UIRepo)(nil)
)

type delegationGrantAuditDetails struct {
	Agent      string  `json:"agent"`
	Kind       string  `json:"kind"`
	MachineIDs []int64 `json:"machine_ids"`
	ExpiresAt  string  `json:"expires_at"`
}

type delegationUpdateAuditDetails struct {
	MachineIDs []int64 `json:"machine_ids"`
	ExpiresAt  string  `json:"expires_at"`
}

type delegationUseAuditDetails struct {
	Machine      string `json:"machine"`
	Tool         string `json:"tool"`
	DelegationID int64  `json:"delegation_id"`
	DecidedBy    string `json:"decided_by"`
}

func (r *UIRepo) ResolveDelegationAgentByID(ctx context.Context, ownerUserID, agentID int64) (uiports.UIOwnedAgentRow, error) {
	return r.ResolveOwnedAgentByID(ctx, ownerUserID, agentID)
}

func (r *UIRepo) ResolveDelegationAgentByHandle(ctx context.Context, ownerUserID int64, agentName, machineName string) (uiports.UIOwnedAgentRow, error) {
	return r.ResolveOwnedAgentByHandle(ctx, ownerUserID, agentName, machineName)
}

func (r *UIRepo) ListOwnedMachinesByIDs(ctx context.Context, ownerUserID int64, machineIDs []int64) ([]domain.Machine, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, owner_user_id, name, kind, is_operator, is_interface, retired_at
		FROM machines
		WHERE owner_user_id = $1 AND id = ANY($2::bigint[])
		ORDER BY id ASC
	`, ownerUserID, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list owned machines by ids: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Machine, 0, len(machineIDs))
	for rows.Next() {
		var machine domain.Machine
		if err := rows.Scan(
			&machine.ID,
			&machine.OwnerUserID,
			&machine.Name,
			&machine.Kind,
			&machine.IsOperator,
			&machine.IsInterface,
			&machine.RetiredAt,
		); err != nil {
			return nil, fmt.Errorf("scan owned machine: %w", err)
		}
		out = append(out, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owned machines: %w", err)
	}
	return out, nil
}

func (r *UIRepo) IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error) {
	var exists bool
	err := r.q(ctx).QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM availabilities
			WHERE liaison_session_id = $1 AND revoked_at IS NULL
		)
	`, sessionID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check liaison session %d: %w", sessionID, err)
	}
	return exists, nil
}

func (r *UIRepo) ListDecisionDelegations(ctx context.Context, ownerUserID int64) ([]uiports.DecisionDelegationViewRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT d.id, d.owner_user_id, d.agent_id, a.name, am.name, d.kind,
		       d.expires_at, d.granted_at, d.updated_at, d.withdrawn_at
		FROM decision_delegations d
		JOIN agents a ON a.id = d.agent_id
		JOIN machines am ON am.id = a.machine_id
		WHERE d.owner_user_id = $1
		ORDER BY d.granted_at DESC, d.id DESC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list decision delegations: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.DecisionDelegationViewRow, 0)
	ids := make([]int64, 0)
	for rows.Next() {
		var (
			row  uiports.DecisionDelegationViewRow
			kind string
		)
		if err := rows.Scan(
			&row.ID,
			&row.OwnerUserID,
			&row.AgentID,
			&row.AgentName,
			&row.AgentMachineName,
			&kind,
			&row.ExpiresAt,
			&row.GrantedAt,
			&row.UpdatedAt,
			&row.WithdrawnAt,
		); err != nil {
			return nil, fmt.Errorf("scan decision delegation: %w", err)
		}
		row.Kind = domain.DecisionDelegationKind(kind)
		out = append(out, row)
		ids = append(ids, row.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate decision delegations: %w", err)
	}
	machinesByDelegation, err := r.loadDelegationMachineRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for idx := range out {
		out[idx].Machines = machinesByDelegation[out[idx].ID]
		if out[idx].Machines == nil {
			out[idx].Machines = make([]uiports.DecisionDelegationMachineRef, 0)
		}
	}
	return out, nil
}

func (r *UIRepo) GetDecisionDelegation(ctx context.Context, ownerUserID, delegationID int64) (uiports.DecisionDelegationViewRow, error) {
	var (
		row  uiports.DecisionDelegationViewRow
		kind string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT d.id, d.owner_user_id, d.agent_id, a.name, am.name, d.kind,
		       d.expires_at, d.granted_at, d.updated_at, d.withdrawn_at
		FROM decision_delegations d
		JOIN agents a ON a.id = d.agent_id
		JOIN machines am ON am.id = a.machine_id
		WHERE d.id = $1 AND d.owner_user_id = $2
	`, delegationID, ownerUserID).Scan(
		&row.ID,
		&row.OwnerUserID,
		&row.AgentID,
		&row.AgentName,
		&row.AgentMachineName,
		&kind,
		&row.ExpiresAt,
		&row.GrantedAt,
		&row.UpdatedAt,
		&row.WithdrawnAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.DecisionDelegationViewRow{}, domain.ErrNotFound
		}
		return uiports.DecisionDelegationViewRow{}, fmt.Errorf("get decision delegation %d: %w", delegationID, err)
	}
	row.Kind = domain.DecisionDelegationKind(kind)
	machinesByDelegation, err := r.loadDelegationMachineRefs(ctx, []int64{row.ID})
	if err != nil {
		return uiports.DecisionDelegationViewRow{}, err
	}
	row.Machines = machinesByDelegation[row.ID]
	if row.Machines == nil {
		row.Machines = make([]uiports.DecisionDelegationMachineRef, 0)
	}
	return row, nil
}

func (r *UIRepo) loadDelegationMachineRefs(ctx context.Context, delegationIDs []int64) (map[int64][]uiports.DecisionDelegationMachineRef, error) {
	out := make(map[int64][]uiports.DecisionDelegationMachineRef, len(delegationIDs))
	if len(delegationIDs) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT dm.delegation_id, m.id, m.name
		FROM decision_delegation_machines dm
		JOIN machines m ON m.id = dm.machine_id
		WHERE dm.delegation_id = ANY($1::bigint[])
		ORDER BY dm.delegation_id ASC, m.name ASC, m.id ASC
	`, delegationIDs)
	if err != nil {
		return nil, fmt.Errorf("load delegation machines: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			delegationID int64
			ref          uiports.DecisionDelegationMachineRef
		)
		if err := rows.Scan(&delegationID, &ref.ID, &ref.Name); err != nil {
			return nil, fmt.Errorf("scan delegation machine: %w", err)
		}
		out[delegationID] = append(out[delegationID], ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delegation machines: %w", err)
	}
	return out, nil
}

func (r *UIRepo) CreateDecisionDelegationTx(ctx context.Context, params uiports.CreateDecisionDelegationParams) (int64, error) {
	var delegationID int64
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		if err := querier.QueryRow(txCtx, `
			INSERT INTO decision_delegations (owner_user_id, agent_id, kind, expires_at, granted_by, granted_at)
			VALUES ($1, $2, $3, $4, $1, $5)
			RETURNING id
		`, params.OwnerUserID, params.AgentID, string(params.Kind), params.ExpiresAt, params.Now).Scan(&delegationID); err != nil {
			return fmt.Errorf("insert decision delegation: %w", err)
		}
		for _, machineID := range params.MachineIDs {
			if _, err := querier.Exec(txCtx, `
				INSERT INTO decision_delegation_machines (delegation_id, machine_id)
				VALUES ($1, $2)
			`, delegationID, machineID); err != nil {
				return fmt.Errorf("insert delegation machine %d: %w", machineID, err)
			}
		}
		ownerID := params.OwnerUserID
		if err := r.insertInvitationAuditLog(txCtx, params.Now, &ownerID, "decision_delegation.grant", "decision_delegation", &delegationID, delegationGrantAuditDetails{
			Agent:      params.AgentHandle,
			Kind:       string(params.Kind),
			MachineIDs: params.MachineIDs,
			ExpiresAt:  params.ExpiresAt.UTC().Format(time.RFC3339Nano),
		}); err != nil {
			return fmt.Errorf("audit decision_delegation.grant: %w", err)
		}
		return nil
	})
	return delegationID, err
}

func (r *UIRepo) UpdateDecisionDelegationTx(ctx context.Context, params uiports.UpdateDecisionDelegationParams) error {
	return NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		var withdrawnAt *time.Time
		err := querier.QueryRow(txCtx, `
			SELECT withdrawn_at
			FROM decision_delegations
			WHERE id = $1 AND owner_user_id = $2
			FOR UPDATE
		`, params.DelegationID, params.OwnerUserID).Scan(&withdrawnAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("lock decision delegation %d: %w", params.DelegationID, err)
		}
		if withdrawnAt != nil {
			return domain.Conflict(
				apiv3.CodeAlreadyWithdrawn,
				"This decision delegation was already withdrawn.",
				"Create a new decision delegation instead.",
			)
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE decision_delegations
			SET expires_at = $1, updated_at = $2
			WHERE id = $3
		`, params.ExpiresAt, params.Now, params.DelegationID); err != nil {
			return fmt.Errorf("update decision delegation %d: %w", params.DelegationID, err)
		}
		if _, err := querier.Exec(txCtx, `
			DELETE FROM decision_delegation_machines
			WHERE delegation_id = $1
		`, params.DelegationID); err != nil {
			return fmt.Errorf("clear delegation machines %d: %w", params.DelegationID, err)
		}
		for _, machineID := range params.MachineIDs {
			if _, err := querier.Exec(txCtx, `
				INSERT INTO decision_delegation_machines (delegation_id, machine_id)
				VALUES ($1, $2)
			`, params.DelegationID, machineID); err != nil {
				return fmt.Errorf("insert delegation machine %d: %w", machineID, err)
			}
		}
		ownerID := params.OwnerUserID
		delegationID := params.DelegationID
		if err := r.insertInvitationAuditLog(txCtx, params.Now, &ownerID, "decision_delegation.update", "decision_delegation", &delegationID, delegationUpdateAuditDetails{
			MachineIDs: params.MachineIDs,
			ExpiresAt:  params.ExpiresAt.UTC().Format(time.RFC3339Nano),
		}); err != nil {
			return fmt.Errorf("audit decision_delegation.update: %w", err)
		}
		return nil
	})
}

func (r *UIRepo) WithdrawDecisionDelegationTx(ctx context.Context, ownerUserID, delegationID int64, now time.Time) (bool, error) {
	var withdrawn bool
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		var withdrawnAt *time.Time
		err := querier.QueryRow(txCtx, `
			SELECT withdrawn_at
			FROM decision_delegations
			WHERE id = $1 AND owner_user_id = $2
			FOR UPDATE
		`, delegationID, ownerUserID).Scan(&withdrawnAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("lock decision delegation %d for withdrawal: %w", delegationID, err)
		}
		if withdrawnAt != nil {
			return nil
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE decision_delegations
			SET withdrawn_at = $1, withdrawn_by = $2
			WHERE id = $3 AND withdrawn_at IS NULL
		`, now, ownerUserID, delegationID); err != nil {
			return fmt.Errorf("withdraw decision delegation %d: %w", delegationID, err)
		}
		ownerID := ownerUserID
		objID := delegationID
		if err := r.insertInvitationAuditLog(txCtx, now, &ownerID, "decision_delegation.withdraw", "decision_delegation", &objID, nil); err != nil {
			return fmt.Errorf("audit decision_delegation.withdraw: %w", err)
		}
		withdrawn = true
		return nil
	})
	return withdrawn, err
}

// AcceptDelegatedFreeToolTx locks the agent's delegations before checking and
// writing so a concurrent withdrawal serializes ahead of any acceptance (#3148).
