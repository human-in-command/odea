package toolaccounts

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) RequestCredentialProbe(ctx context.Context, ownerUserID, accountID int64) {
	if err := s.requestCredentialProbe(ctx, ownerUserID, accountID); err != nil && s.logger != nil {
		s.logger.WarnContext(ctx, "credential probe not requested",
			slog.Int64("tool_account_id", accountID), slog.String("error", err.Error()))
	}
}

func (s *Service) requestCredentialProbe(ctx context.Context, ownerUserID, accountID int64) error {
	acc, err := s.ownedAccount(ctx, ownerUserID, accountID)
	if err != nil {
		return err
	}
	machines, err := s.stores.ManagedCredentials.ListMachinesLastSeen(ctx, ownerUserID)
	if err != nil {
		return err
	}
	machineIDs := make([]int64, 0, len(machines))
	for _, machine := range machines {
		machineIDs = append(machineIDs, machine.ID)
	}
	choices, err := s.stores.InventoryChoices.ListInventoryChoicesByMachines(ctx, machineIDs)
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	machine, found := domain.CredentialProbeMachine(acc, machines, choices, now)
	if !found {
		return nil
	}
	return s.probeCredentialIfDue(ctx, acc, machine.ID, now)
}

func (s *Service) probePendingCredentials(ctx context.Context, actor domain.Actor, now time.Time) error {
	if s.stores.ManagedCredentials == nil {
		return nil
	}
	accounts, err := s.managedAccountsOf(ctx, actor)
	if err != nil {
		return err
	}
	for _, acc := range accounts {
		if err := s.probeCredentialIfDue(ctx, acc, actor.MachineID, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) managedAccountsOf(ctx context.Context, actor domain.Actor) ([]domain.ToolAccount, error) {
	if s.stores.ManagedCredentials == nil || actor.UserID <= 0 {
		return nil, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, actor.MachineID)
	if err != nil {
		return nil, err
	}
	return domain.ManagedAccountsForMachine(accounts, actor.MachineName, choices), nil
}

func (s *Service) probeCredentialIfDue(ctx context.Context, acc domain.ToolAccount, machineID int64, now time.Time) error {
	if !domain.CredentialProbeDue(acc.CredentialState, nil, now) {
		return nil
	}
	lastProbe, err := s.stores.ManagedCredentials.LastCredentialProbeAt(ctx, acc.ID)
	if err != nil {
		return err
	}
	if !domain.CredentialProbeDue(acc.CredentialState, lastProbe, now) {
		return nil
	}
	params, err := json.Marshal(apiv3.CredentialProbeParameters{MachineID: machineID, Provider: acc.Provider, ToolAccountID: acc.ID})
	if err != nil {
		return fmt.Errorf("marshal credential probe of account %d: %w", acc.ID, err)
	}
	accountID := acc.ID
	created, err := s.stores.Launches.CreateAction(ctx, domain.Action{
		Type:                apiv3.ActionAccountCredentialProbe,
		TargetToolAccountID: &accountID,
		RequesterKind:       domain.RequesterKindOperator,
		RequesterHandle:     "Odea",
		Depth:               1,
		State:               domain.ActionStateRequested,
		Parameters:          params,
		RequestedAt:         now,
	})
	if err != nil {
		return err
	}
	s.publishMachineWake(ctx, machineID, domain.LiveActionRequested{ActionID: created.ID, MachineID: machineID, Type: created.Type})
	return nil
}

func (s *Service) ApplyCredentialProbeInTx(txCtx context.Context, updated domain.Action, payload ActionResultPayload) error {
	if updated.Type != apiv3.ActionAccountCredentialProbe || updated.State != domain.ActionStateDone || updated.TargetToolAccountID == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal credential probe result: %w", err)
	}
	var result apiv3.CredentialProbeResult
	apiv3.DecodeObject(raw, &result)
	state, said := domain.CredentialStateAfterProbe(result.Status)
	if !said {
		return nil
	}
	if err := s.stores.ManagedCredentials.RecordCredentialState(txCtx, *updated.TargetToolAccountID, result.Fingerprint, state); err != nil {
		return err
	}
	return s.sayProviderAnswer(txCtx, *updated.TargetToolAccountID, state)
}
