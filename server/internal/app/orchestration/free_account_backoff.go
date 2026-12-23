package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// Unified failure -> retry_at cooldown management for free-tier accounts
// (OpenRouter, OpenCode Zen, etc.). Failures advance capabilities.backoff;
// once backoff.until passes, the next real launch candidate tries again and
// a successful launch clears the backoff counter back to zero.

func (s *Service) updateFreeAccountBackoffAfterAction(
	ctx context.Context,
	actor domain.Actor,
	act domain.Action,
	in ActionResultInput,
	payload map[string]any,
	now time.Time,
) {
	if !isSpawnActionType(act.Type) || actor.UserID <= 0 {
		return
	}
	switch act.State {
	case domain.ActionStateFailed:
		reason := extractActionFailureReason(in, payload)
		s.recordFreeAccountFailureBackoff(ctx, actor.UserID, actor.MachineID, act, reason, nil, now)
	case domain.ActionStateDone:
		s.noteFreeAccountSuccess(pauseSuccess{ownerUserID: actor.UserID, machineID: actor.MachineID, act: &act})
		// A launch that holds the single trial of its account is over only at its
		// first successful turn (ReportTurnSuccess), not when the process started.
		s.clearFreeAccountBackoffOnSuccess(ctx, actor.UserID, actor.MachineID, act, false, now)
	}
}

// recordFreeAccountFailureBackoff pauses the free account of a failed launch or
// turn. A failed read or write is queued for a retry.
func (s *Service) recordFreeAccountFailureBackoff(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	reason string,
	minUntil *time.Time,
	now time.Time,
) {
	if ownerUserID <= 0 {
		return
	}
	if minUntil == nil && !domain.IsFreeFailureTriggeringBackoff(reason) {
		return
	}
	pause := pendingPause{
		successLog: successLog{ownerUserID: ownerUserID},
		machineID:  machineID, act: act, reason: reason, minUntil: minUntil,
	}
	acc, ok, err := s.resolveActionFreeAccount(ctx, ownerUserID, machineID, act)
	if err != nil {
		s.deferPause(actionPauseKey(act.ID), pause, now, err)
		return
	}
	if !ok {
		return
	}
	pause.accountID = acc.ID
	if err := s.recordFreeAccountBackoffInTx(ctx, acc, reason, minUntil, now); err != nil {
		s.deferPause(accountPauseKey(acc.ID), pause, now, err)
		return
	}
	s.deferred.remove(accountPauseKey(acc.ID))
}

// clearFreeAccountBackoffOnSuccess lifts the pause of the account a launch or
// turn succeeded on. A failure is only logged: the pause ends by itself.
func (s *Service) clearFreeAccountBackoffOnSuccess(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	afterTurn bool,
	now time.Time,
) {
	if ownerUserID <= 0 {
		return
	}
	acc, ok, err := s.resolveActionFreeAccount(ctx, ownerUserID, machineID, act)
	if err != nil {
		s.deferredLogger().Warn("free account pause not lifted", "action_id", act.ID, "error", err)
		return
	}
	if !ok || domain.ReadAccountBackoff(acc.Capabilities) == nil {
		return
	}
	if !afterTurn && domain.TrialUntil(acc.Capabilities, now.UTC()) != nil {
		return
	}
	cleared := domain.WriteAccountBackoff(acc.Capabilities, nil)
	if _, err := s.stores.ToolAccounts.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID:  acc.OwnerUserID,
		Provider:     acc.Provider,
		Label:        acc.Label,
		Type:         acc.Type,
		Capabilities: cleared,
		Key:          acc.Key,
	}); err != nil {
		s.deferredLogger().Warn("free account pause not lifted", "account_id", acc.ID, "provider", acc.Provider, "error", err)
	}
}

// recordFreeAccountBackoffInTx persists an advanced retry_at backoff on a
// BillingTierFree account. Non-free accounts are left untouched.
func (s *Service) recordFreeAccountBackoffInTx(
	ctx context.Context,
	acc domain.ToolAccount,
	reason string,
	minUntil *time.Time,
	now time.Time,
) error {
	if domain.EffectiveAccountBillingTier(acc) != domain.BillingTierFree {
		return nil
	}
	prev := domain.ReadAccountBackoff(acc.Capabilities)
	next := domain.AdvanceAccountBackoff(prev, reason, now, minUntil)
	updatedCaps := domain.WriteAccountBackoff(acc.Capabilities, &next)
	_, err := s.stores.ToolAccounts.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID:  acc.OwnerUserID,
		Provider:     acc.Provider,
		Label:        acc.Label,
		Type:         acc.Type,
		Capabilities: updatedCaps,
		Key:          acc.Key,
	})
	return err
}

// resolveActionFreeAccount finds the free account an action ran on; false when
// there is none, an error when it could not be read.
func (s *Service) resolveActionFreeAccount(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
) (domain.ToolAccount, bool, error) {
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, ownerUserID)
	if err != nil || len(accounts) == 0 {
		return domain.ToolAccount{}, false, err
	}
	byID := make(map[int64]domain.ToolAccount, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	if act.TargetToolAccountID != nil && *act.TargetToolAccountID > 0 {
		if acc, ok := byID[*act.TargetToolAccountID]; ok {
			return acc, domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree, nil
		}
	}
	acc, matched, err := s.findInstallationAccount(ctx, machineID, act.TargetInstallationID, byID)
	if err != nil {
		return domain.ToolAccount{}, false, err
	}
	if matched {
		return acc, domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree, nil
	}
	acc, ok := findFreeAccountFromActionParams(act.Parameters, accounts)
	return acc, ok, nil
}

func (s *Service) findInstallationAccount(
	ctx context.Context,
	machineID int64,
	instID *int64,
	byID map[int64]domain.ToolAccount,
) (domain.ToolAccount, bool, error) {
	if instID == nil || *instID <= 0 || machineID <= 0 {
		return domain.ToolAccount{}, false, nil
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, machineID)
	if err != nil {
		return domain.ToolAccount{}, false, err
	}
	for _, inst := range insts {
		if inst.ID == *instID && inst.ToolAccountID != nil {
			acc, ok := byID[*inst.ToolAccountID]
			return acc, ok, nil
		}
	}
	return domain.ToolAccount{}, false, nil
}

func findFreeAccountFromActionParams(raw []byte, accounts []domain.ToolAccount) (domain.ToolAccount, bool) {
	var params struct {
		Tool     string `json:"tool"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &params)
	}
	prov := domain.ResolveUsageSessionProvider(params.Provider, params.Tool, params.Tool)
	if prov == "" {
		return domain.ToolAccount{}, false
	}
	for _, acc := range accounts {
		if strings.EqualFold(strings.TrimSpace(acc.Provider), prov) &&
			domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
}

// resolveOutOfCreditToolAccount resolves the target tool account for an
// out-of-credit event with strict precedence:
//  1. An account bound to the reporting active (non-retired) machine's
//     installations (preferring an installation matching tool, if supplied);
//  2. Otherwise, an account for the same provider bound to at least one active
//     machine (via GetToolAccountByOwnerAndProvider);
//  3. Otherwise, an unbound legacy/orphan account for that provider, or a newly
//     created default account when none exists.
//
// A failed read chooses no account.
func (s *Service) resolveOutOfCreditToolAccount(ctx context.Context, actor domain.Actor, prov, tool string) (domain.ToolAccount, error) {
	bound, ok, err := s.machineBoundToolAccount(ctx, actor, prov, tool)
	if err != nil || ok {
		return bound, err
	}
	acc, err := s.stores.ToolAccounts.GetToolAccountByOwnerAndProvider(ctx, actor.UserID, prov)
	if errors.Is(err, domain.ErrNotFound) {
		return s.stores.ToolAccounts.UpsertToolAccount(ctx, domain.ToolAccount{
			OwnerUserID: actor.UserID,
			Provider:    prov,
			Label:       prov,
			Type:        "subscription",
			Key:         prov + ":default",
		})
	}
	return acc, err
}

// machineBoundToolAccount is the account bound to the reporting machine's
// installations; false when a machine that is unknown or retired, or none of its
// installations, holds one.
func (s *Service) machineBoundToolAccount(ctx context.Context, actor domain.Actor, prov, tool string) (domain.ToolAccount, bool, error) {
	none := domain.ToolAccount{}
	_, retired, err := s.stores.ToolConnections.GetMachineOwnership(ctx, actor.MachineID)
	if errors.Is(err, domain.ErrNotFound) {
		return none, false, nil
	}
	if err != nil || retired {
		return none, false, err
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
	if err != nil || len(insts) == 0 {
		return none, false, err
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		return none, false, err
	}
	acc, ok := pickMachineBoundToolAccount(insts, accounts, prov, tool)
	return acc, ok, nil
}

func pickMachineBoundToolAccount(insts []domain.Installation, accounts []domain.ToolAccount, prov, tool string) (domain.ToolAccount, bool) {
	byID := indexProviderAccounts(accounts, prov)
	if len(byID) == 0 {
		return domain.ToolAccount{}, false
	}
	if normTool := domain.NormalizeToolAlias(strings.TrimSpace(tool)); normTool != "" {
		if acc, ok := matchToolInstallationAccount(insts, normTool, byID); ok {
			return acc, true
		}
	}
	for _, inst := range insts {
		if acc, ok := matchInstallationToolAccount(inst, byID); ok {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
}

func indexProviderAccounts(accounts []domain.ToolAccount, prov string) map[int64]domain.ToolAccount {
	byID := make(map[int64]domain.ToolAccount, len(accounts))
	for _, a := range accounts {
		if strings.EqualFold(strings.TrimSpace(a.Provider), prov) {
			byID[a.ID] = a
		}
	}
	return byID
}

func matchToolInstallationAccount(insts []domain.Installation, normTool string, byID map[int64]domain.ToolAccount) (domain.ToolAccount, bool) {
	for _, inst := range insts {
		if !strings.EqualFold(domain.NormalizeToolAlias(inst.Tool), normTool) {
			continue
		}
		if acc, ok := matchInstallationToolAccount(inst, byID); ok {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
}

func matchInstallationToolAccount(inst domain.Installation, byID map[int64]domain.ToolAccount) (domain.ToolAccount, bool) {
	if inst.ToolAccountID != nil && *inst.ToolAccountID > 0 {
		if acc, ok := byID[*inst.ToolAccountID]; ok {
			return acc, true
		}
	}
	for _, ia := range inst.Accounts {
		if acc, ok := byID[ia.ToolAccountID]; ia.ToolAccountID > 0 && ok {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
}

// claimLaunchTrialInTx takes the single trial of a free account for a launch aimed at
// it once its pause ended without a time the tool gave (domain/free_trial.go), in
// the launch's own transaction. A launch that lost it to another is refused; one
// that confirmed the exhausted account does not take it.
func (s *Service) claimLaunchTrialInTx(txCtx context.Context, input launchCreationInput) error {
	if input.sel.targetAccountID == nil || input.in.ConfirmExhausted {
		return nil
	}
	for _, acc := range input.ownerAccounts {
		if acc.ID != *input.sel.targetAccountID {
			continue
		}
		if domain.EffectiveAccountBillingTier(acc) != domain.BillingTierFree ||
			domain.TrialOutcomeOf(acc.Capabilities, input.now) != domain.TrialClaimable {
			return nil
		}
		until := input.now.Add(domain.TrialWindow)
		claimed, err := s.stores.ToolAccounts.ClaimAccountTrial(txCtx, acc.ID, input.now, until)
		if err != nil {
			return err
		}
		if !claimed {
			return domain.TrialRefusal(acc, until)
		}
		return nil
	}
	return nil
}

// clearFreeAccountBackoffAfterTurn ends the pause of a free account, and with it the
// single trial, at the first successful turn of the session launched on it. A turn
// clears unconditionally, so it needs no instant.
func (s *Service) clearFreeAccountBackoffAfterTurn(ctx context.Context, sess domain.SessionDetail) {
	s.noteFreeAccountSuccess(pauseSuccess{ownerUserID: sess.OwnerUserID, machineID: sess.MachineID, sess: &sess})
	act, err := s.stores.SpawnActions.FindSpawnActionForSession(ctx, sess.ID, sess.MachineID, sess.SessionKey)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			s.warnRead("launch of the session", sess.ID, err)
		}
		return
	}
	s.clearFreeAccountBackoffOnSuccess(ctx, sess.OwnerUserID, sess.MachineID, act, true, time.Time{})
}
