package orchestration

import (
	"context"
	"errors"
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
		s.recordFreeAccountFailureBackoff(ctx, actor.UserID, actor.MachineID, act, nil, reason, nil, now)
	case domain.ActionStateDone:
		s.noteFreeAccountSuccess(pauseSuccess{ownerUserID: actor.UserID, machineID: actor.MachineID, act: &act})
		// A launch that holds the single trial of its account is over only at its
		// first successful turn (ReportTurnSuccess), not when the process started.
		s.clearFreeAccountBackoffOnSuccess(ctx, actor.UserID, actor.MachineID, act, nil, false, now)
	}
}

// recordFreeAccountFailureBackoff pauses the free account of a failed launch or
// turn, or each one it may have run on when nothing says which; sess is the session
// of the turn, nil for a launch. A failed read or write is queued for a retry.
func (s *Service) recordFreeAccountFailureBackoff(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	sess *domain.SessionDetail,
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
		machineID:  machineID, act: act, sess: sess, reason: reason, minUntil: minUntil,
	}
	concerned, err := s.resolveActionAccounts(ctx, ownerUserID, machineID, act, sess)
	if err != nil {
		s.deferPause(actionPauseKey(act.ID), pause, now, err)
		return
	}
	for _, acc := range concerned.free() {
		own := pause
		own.accountID = acc.ID
		if err := s.recordFreeAccountBackoffInTx(ctx, acc, concerned.shared, reason, minUntil, now); err != nil {
			s.deferPause(accountPauseKey(acc.ID), own, now, err)
			continue
		}
		s.deferred.remove(accountPauseKey(acc.ID))
	}
}

// clearFreeAccountBackoffOnSuccess lifts the pause of the account a launch or
// turn succeeded on. A success that does not say its account lifts only the pauses
// that do not either. A failure is only logged: the pause ends by itself.
func (s *Service) clearFreeAccountBackoffOnSuccess(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	sess *domain.SessionDetail,
	afterTurn bool,
	now time.Time,
) {
	if ownerUserID <= 0 {
		return
	}
	ran, err := s.resolveActionAccounts(ctx, ownerUserID, machineID, act, sess)
	if err != nil {
		s.deferredLogger().Warn("free account pause not lifted", "action_id", act.ID, "error", err)
		return
	}
	for _, acc := range ran.free() {
		if domain.ReadAccountBackoff(acc.Capabilities) == nil || (ran.shared && !domain.HasSharedPause(acc.Capabilities)) {
			continue
		}
		if !afterTurn && domain.TrialUntil(acc.Capabilities, now.UTC()) != nil {
			continue
		}
		if err := s.saveAccountCapabilities(ctx, acc, domain.WriteAccountBackoff(acc.Capabilities, nil)); err != nil {
			s.deferredLogger().Warn("free account pause not lifted", "account_id", acc.ID, "provider", acc.Provider, "error", err)
		}
	}
}

// recordFreeAccountBackoffInTx persists an advanced retry_at backoff on a
// BillingTierFree account. Non-free accounts are left untouched. shared: the failure
// may be another account's.
func (s *Service) recordFreeAccountBackoffInTx(
	ctx context.Context,
	acc domain.ToolAccount,
	shared bool,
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
	if shared {
		updatedCaps = domain.MarkSharedRefusal(updatedCaps, domain.SharedRefusalOfPause(next))
	}
	return s.saveAccountCapabilities(ctx, acc, updatedCaps)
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
	s.clearFreeAccountBackoffOnSuccess(ctx, sess.OwnerUserID, sess.MachineID, act, &sess, true, time.Time{})
}
