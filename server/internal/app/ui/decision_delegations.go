package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type DecisionDelegationView struct {
	ID               int64
	AgentID          int64
	AgentName        string
	AgentMachineName string
	AgentHandle      string
	Kind             domain.DecisionDelegationKind
	Status           domain.DecisionDelegationStatus
	Machines         []uiports.DecisionDelegationMachineRef
	ExpiresAt        time.Time
	GrantedAt        time.Time
	UpdatedAt        *time.Time
	WithdrawnAt      *time.Time
}

func (s *Service) ListDecisionDelegations(ctx context.Context, actor domain.Actor) ([]DecisionDelegationView, error) {
	if ref := domain.ValidateDecisionDelegationOwner(actor); ref != nil {
		return nil, ref
	}
	rows, err := s.stores.DecisionDelegations.ListDecisionDelegations(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("list decision delegations: %w", err)
	}
	now := s.clock.Now().UTC()
	out := make([]DecisionDelegationView, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildDecisionDelegationView(row, now))
	}
	return out, nil
}

func (s *Service) CreateDecisionDelegation(ctx context.Context, actor domain.Actor, input CreateDecisionDelegationInput) (DecisionDelegationView, error) {
	if ref := domain.ValidateDecisionDelegationOwner(actor); ref != nil {
		return DecisionDelegationView{}, ref
	}
	now := s.clock.Now().UTC()
	expiresAt, err := parseDecisionDelegationExpiry(input.ExpiresAt)
	if err != nil {
		return DecisionDelegationView{}, err
	}
	kind, machineIDs, ref := domain.ValidateDecisionDelegationGrant(input.Kind, input.MachineIDs, expiresAt, now)
	if ref != nil {
		return DecisionDelegationView{}, ref
	}
	agent, err := s.resolveDelegationAgent(ctx, actor.UserID, input.AgentRef)
	if err != nil {
		return DecisionDelegationView{}, err
	}
	if err := s.verifyOwnedActiveDelegationMachines(ctx, actor.UserID, machineIDs); err != nil {
		return DecisionDelegationView{}, err
	}
	delegationID, err := s.stores.DecisionDelegations.CreateDecisionDelegationTx(ctx, uiports.CreateDecisionDelegationParams{
		OwnerUserID: actor.UserID,
		AgentID:     agent.ID,
		AgentHandle: domain.FormatAgentHandle(agent.Name, agent.MachineName, false),
		Kind:        kind,
		MachineIDs:  machineIDs,
		ExpiresAt:   expiresAt,
		Now:         now,
	})
	if err != nil {
		return DecisionDelegationView{}, fmt.Errorf("create decision delegation: %w", err)
	}
	row, err := s.stores.DecisionDelegations.GetDecisionDelegation(ctx, actor.UserID, delegationID)
	if err != nil {
		return DecisionDelegationView{}, fmt.Errorf("load created decision delegation %d: %w", delegationID, err)
	}
	return buildDecisionDelegationView(row, now), nil
}

func (s *Service) UpdateDecisionDelegation(ctx context.Context, actor domain.Actor, input UpdateDecisionDelegationInput) (DecisionDelegationView, error) {
	if ref := domain.ValidateDecisionDelegationOwner(actor); ref != nil {
		return DecisionDelegationView{}, ref
	}
	if input.DelegationID <= 0 {
		return DecisionDelegationView{}, domain.NotFound(apiv3.CodeNotFound, "Decision delegation not found.", "Verify delegation_id.")
	}
	current, err := s.stores.DecisionDelegations.GetDecisionDelegation(ctx, actor.UserID, input.DelegationID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DecisionDelegationView{}, domain.NotFound(apiv3.CodeNotFound, "Decision delegation not found.", "Reload the delegations list.")
		}
		return DecisionDelegationView{}, fmt.Errorf("load decision delegation %d: %w", input.DelegationID, err)
	}
	if current.WithdrawnAt != nil {
		return DecisionDelegationView{}, domain.Conflict(
			apiv3.CodeAlreadyWithdrawn,
			"This decision delegation was already withdrawn.",
			"Create a new decision delegation instead.",
		)
	}
	now := s.clock.Now().UTC()
	nextExpiry := current.ExpiresAt
	if input.HasExpiresAt {
		nextExpiry, err = parseDecisionDelegationExpiry(input.ExpiresAt)
		if err != nil {
			return DecisionDelegationView{}, err
		}
	}
	nextMachines := make([]int64, 0, len(current.Machines))
	for _, machineRef := range current.Machines {
		nextMachines = append(nextMachines, machineRef.ID)
	}
	if input.HasMachines {
		nextMachines = input.MachineIDs
	}
	_, machineIDs, ref := domain.ValidateDecisionDelegationGrant(string(current.Kind), nextMachines, nextExpiry, now)
	if ref != nil {
		return DecisionDelegationView{}, ref
	}
	if err := s.verifyOwnedActiveDelegationMachines(ctx, actor.UserID, machineIDs); err != nil {
		return DecisionDelegationView{}, err
	}
	if err := s.stores.DecisionDelegations.UpdateDecisionDelegationTx(ctx, uiports.UpdateDecisionDelegationParams{
		OwnerUserID:  actor.UserID,
		DelegationID: input.DelegationID,
		MachineIDs:   machineIDs,
		ExpiresAt:    nextExpiry,
		Now:          now,
	}); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DecisionDelegationView{}, domain.NotFound(apiv3.CodeNotFound, "Decision delegation not found.", "Reload the delegations list.")
		}
		return DecisionDelegationView{}, fmt.Errorf("update decision delegation %d: %w", input.DelegationID, err)
	}
	updated, err := s.stores.DecisionDelegations.GetDecisionDelegation(ctx, actor.UserID, input.DelegationID)
	if err != nil {
		return DecisionDelegationView{}, fmt.Errorf("load updated decision delegation %d: %w", input.DelegationID, err)
	}
	return buildDecisionDelegationView(updated, now), nil
}

func (s *Service) WithdrawDecisionDelegation(ctx context.Context, actor domain.Actor, delegationID int64) (WithdrawDecisionDelegationResult, error) {
	if ref := domain.ValidateDecisionDelegationOwner(actor); ref != nil {
		return WithdrawDecisionDelegationResult{}, ref
	}
	if delegationID <= 0 {
		return WithdrawDecisionDelegationResult{}, domain.NotFound(apiv3.CodeNotFound, "Decision delegation not found.", "Verify delegation_id.")
	}
	now := s.clock.Now().UTC()
	withdrawn, err := s.stores.DecisionDelegations.WithdrawDecisionDelegationTx(ctx, actor.UserID, delegationID, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return WithdrawDecisionDelegationResult{}, domain.NotFound(apiv3.CodeNotFound, "Decision delegation not found.", "Reload the delegations list.")
		}
		return WithdrawDecisionDelegationResult{}, fmt.Errorf("withdraw decision delegation %d: %w", delegationID, err)
	}
	if !withdrawn {
		return WithdrawDecisionDelegationResult{}, domain.Conflict(
			apiv3.CodeAlreadyWithdrawn,
			"This decision delegation was already withdrawn.",
			"Reload the delegations list.",
		)
	}
	return WithdrawDecisionDelegationResult{
		DelegationID: delegationID,
		WithdrawnAt:  now,
	}, nil
}

func (s *Service) resolveDelegationAgent(ctx context.Context, ownerUserID int64, rawRef string) (uiports.UIOwnedAgentRow, error) {
	ref := strings.TrimSpace(rawRef)
	if ref == "" {
		return uiports.UIOwnedAgentRow{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"An agent is required for a decision delegation.",
			"Provide one of your agents as name@machine or numeric ID.",
			apiv3.FieldProblem{Name: "agent", Problem: "required"},
		)
	}
	var (
		row uiports.UIOwnedAgentRow
		err error
	)
	if parsedID, parseErr := strconv.ParseInt(ref, 10, 64); parseErr == nil && parsedID > 0 {
		row, err = s.stores.DecisionDelegationLookup.ResolveDelegationAgentByID(ctx, ownerUserID, parsedID)
	} else {
		agentName, machineName, hasSep := strings.Cut(ref, "@")
		if !hasSep || strings.TrimSpace(agentName) == "" || strings.TrimSpace(machineName) == "" {
			return uiports.UIOwnedAgentRow{}, domain.NotFound(
				apiv3.CodeUnknownAgent,
				fmt.Sprintf("Unknown agent %q.", ref),
				"Use one of your own agents as name@machine or by ID.",
			)
		}
		row, err = s.stores.DecisionDelegationLookup.ResolveDelegationAgentByHandle(ctx, ownerUserID, strings.TrimSpace(agentName), strings.TrimSpace(machineName))
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIOwnedAgentRow{}, domain.NotFound(
				apiv3.CodeUnknownAgent,
				fmt.Sprintf("Unknown agent %q.", ref),
				"Choose an agent owned by you.",
			)
		}
		return uiports.UIOwnedAgentRow{}, fmt.Errorf("resolve delegation agent %q: %w", ref, err)
	}
	return row, nil
}

func (s *Service) verifyOwnedActiveDelegationMachines(ctx context.Context, ownerUserID int64, machineIDs []int64) error {
	machines, err := s.stores.DecisionDelegationLookup.ListOwnedMachinesByIDs(ctx, ownerUserID, machineIDs)
	if err != nil {
		return fmt.Errorf("lookup delegation machines: %w", err)
	}
	byID := make(map[int64]domain.Machine, len(machines))
	for _, machine := range machines {
		byID[machine.ID] = machine
	}
	for _, machineID := range machineIDs {
		machine, ok := byID[machineID]
		if !ok || machine.IsOperator || machine.IsInterface || machine.Kind != "machine" {
			return domain.NotFound(
				apiv3.CodeNoMachine,
				fmt.Sprintf("Machine %d was not found.", machineID),
				"Choose active machines owned by you.",
			)
		}
		if machine.RetiredAt != nil {
			return domain.Conflict(
				apiv3.CodeMachineRetired,
				fmt.Sprintf("Machine %q has been retired.", machine.Name),
				"Choose active non-retired machines.",
			)
		}
	}
	return nil
}

func parseDecisionDelegationExpiry(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"An end date is required for a decision delegation.",
			"Set expires_at to an RFC3339 timestamp at most 30 days ahead.",
			apiv3.FieldProblem{Name: "expires_at", Problem: "required"},
		)
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, trimmed)
	}
	if err != nil {
		return time.Time{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Expiry must be an ISO-8601 UTC timestamp.",
			"Provide a valid RFC3339 timestamp in expires_at.",
			apiv3.FieldProblem{Name: "expires_at", Problem: "invalid_format"},
		)
	}
	return parsed.UTC(), nil
}

func buildDecisionDelegationView(row uiports.DecisionDelegationViewRow, now time.Time) DecisionDelegationView {
	machineIDs := make([]int64, 0, len(row.Machines))
	for _, machineRef := range row.Machines {
		machineIDs = append(machineIDs, machineRef.ID)
	}
	model := domain.DecisionDelegation{
		ID:          row.ID,
		OwnerUserID: row.OwnerUserID,
		AgentID:     row.AgentID,
		Kind:        row.Kind,
		MachineIDs:  machineIDs,
		ExpiresAt:   row.ExpiresAt,
		GrantedAt:   row.GrantedAt,
		UpdatedAt:   row.UpdatedAt,
		WithdrawnAt: row.WithdrawnAt,
	}
	machines := row.Machines
	if machines == nil {
		machines = make([]uiports.DecisionDelegationMachineRef, 0)
	}
	return DecisionDelegationView{
		ID:               row.ID,
		AgentID:          row.AgentID,
		AgentName:        row.AgentName,
		AgentMachineName: row.AgentMachineName,
		AgentHandle:      domain.FormatAgentHandle(row.AgentName, row.AgentMachineName, false),
		Kind:             row.Kind,
		Status:           model.Status(now),
		Machines:         machines,
		ExpiresAt:        row.ExpiresAt.UTC(),
		GrantedAt:        row.GrantedAt.UTC(),
		UpdatedAt:        row.UpdatedAt,
		WithdrawnAt:      row.WithdrawnAt,
	}
}
