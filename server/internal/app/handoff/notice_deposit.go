package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type inTurnNoticeDepositPrep struct {
	prep            preparedHandoff
	handoffParams   []byte
	loaded          shared.HandoffContext
	targetInstID    *int64
	targetAccountID *int64
	resolvedProv    string
	ownerAccounts   []domain.ToolAccount
	reqAgentID      *int64
	reqSessionID    *int64
	handle          string
	reason          string
}

func (s *Service) depositInTurnNoticeHandoffNote(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	notice domain.AutoHandoffNotice,
	trimmed string,
) (domain.Handoff, domain.Action, error) {
	now := s.clock.Now().UTC()
	prepData, err := s.prepareInTurnNoticeDeposit(ctx, actor, sess, notice, now)
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	var (
		outHandoff domain.Handoff
		outAction  domain.Action
		stageLines []domain.HandoffTransferredThread
		launched   bool
	)
	acquired, lockErr := s.withAutoHandoffOwnerLock(ctx, sess.OwnerUserID, func(lockCtx context.Context) error {
		paceWaits, queuedAhead, pErr := s.inTurnDepositPaceWaits(lockCtx, sess.OwnerUserID, sess.ID, now)
		if pErr != nil {
			return pErr
		}
		if !paceWaits && !queuedAhead && !prepData.prep.WaitsForLevels {
			launched = true
			var lErr error
			outHandoff, outAction, stageLines, lErr = s.launchInTurnNoticeImmediateTx(lockCtx, actor, sess, notice, prepData, trimmed, now)
			return lErr
		}
		if s.stores.AutoHandoffQueue == nil {
			return domain.Conflict(
				apiv3.CodeHandoffInProgress,
				"Owner automatic handoff pace is active; retry shortly.",
				"Wait up to 1 minute and deposit your handoff note again.",
			)
		}
		var qErr error
		outHandoff, stageLines, qErr = s.queueInTurnNoticeDepositTx(lockCtx, actor, sess, notice, prepData, trimmed, now)
		return qErr
	})
	if lockErr != nil {
		return domain.Handoff{}, domain.Action{}, lockErr
	}
	if !acquired {
		if s.stores.AutoHandoffQueue == nil {
			return domain.Handoff{}, domain.Action{}, domain.Conflict(
				apiv3.CodeHandoffInProgress,
				"Owner automatic handoff pace lock is busy; retry shortly.",
				"Wait a moment and deposit your handoff note again.",
			)
		}
		outHandoff, stageLines, err = s.queueInTurnNoticeDepositTx(ctx, actor, sess, notice, prepData, trimmed, now)
		if err != nil {
			return domain.Handoff{}, domain.Action{}, err
		}
	}
	outHandoff.WaitsForLevels = prepData.prep.WaitsForLevels
	s.publishHandoffStageLines(ctx, outHandoff.ID, stageLines, now)
	if launched {
		if s.ephemeral != nil {
			cooldownKey := fmt.Sprintf("auto_handoff_cooldown:%d", sess.ID)
			_ = s.ephemeral.SetKV(ctx, cooldownKey, []byte(now.Format(time.RFC3339)), time.Hour)
		}
		s.recordAutoHandoffOwnerTrigger(ctx, sess.OwnerUserID, now)
		shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
			ActionID:  outAction.ID,
			HandoffID: outHandoff.ID,
			Type:      outAction.Type,
		})
	}
	ownerID := sess.OwnerUserID
	shared.RecordHandoffNoteConduct(ctx, s.conductRepo, s.logger, trimmed, sess.AgentID, sess.ID, &ownerID, now)
	return outHandoff, outAction, nil
}

func (s *Service) prepareInTurnNoticeDeposit(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	notice domain.AutoHandoffNotice,
	now time.Time,
) (inTurnNoticeDepositPrep, error) {
	prep, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		TriggerKind: domain.HandoffTriggerAuto,
		ActorKind:   actor.Kind,
	})
	if errors.Is(err, domain.ErrOutsideLevels) {
		prep.WaitsForLevels, prep.WaitCause, err = true, domain.HandoffWaitCauseOf(err), nil
	}
	if err != nil {
		return inTurnNoticeDepositPrep{}, err
	}
	targetMajor, consent, err := s.handoffSetupRefusal(ctx, actor.Kind, sess, prep.Tool)
	if err != nil {
		return inTurnNoticeDepositPrep{}, err
	}
	if consent != nil {
		return inTurnNoticeDepositPrep{}, depositRefusal(consent, actor.Kind)
	}
	if prep.TargetMajor == "" {
		prep.TargetMajor = targetMajor
	}
	handoffParams, err := s.buildRequestHandoffParams(ctx, sess, prep, RequestHandoffInput{TriggerKind: domain.HandoffTriggerAuto}, 0)
	if err != nil {
		return inTurnNoticeDepositPrep{}, err
	}
	loaded := s.loadHandoffContext(ctx, sess, now)
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(ctx, sess, prep)
	if err != nil {
		return inTurnNoticeDepositPrep{}, err
	}
	reqAgentID, reqSessionID, handle := requestHandoffRequester(actor, sess)
	return inTurnNoticeDepositPrep{
		prep:            prep,
		handoffParams:   handoffParams,
		loaded:          loaded,
		targetInstID:    targetInstID,
		targetAccountID: targetAccountID,
		resolvedProv:    resolvedProv,
		ownerAccounts:   ownerAccounts,
		reqAgentID:      reqAgentID,
		reqSessionID:    reqSessionID,
		handle:          handle,
		reason:          fmt.Sprintf("Pre-compaction handoff: context reached %d tokens (threshold %d).", notice.ContextUsed, notice.EffectiveThreshold),
	}, nil
}

func (s *Service) inTurnDepositPaceWaits(ctx context.Context, ownerUserID, sessionID int64, now time.Time) (paceWaits, queuedAhead bool, err error) {
	if s.isAutoHandoffOwnerRateLimited(ctx, ownerUserID, now) {
		paceWaits = true
	}
	if s.stores.AutoHandoffQueue != nil {
		lastAt, err := s.stores.AutoHandoffQueue.GetOwnerLastAutoHandoffAt(ctx, ownerUserID)
		if err != nil {
			return false, false, err
		}
		if domain.AutoHandoffPaceWaits(lastAt, now) {
			paceWaits = true
		}
		queued, err := s.stores.AutoHandoffQueue.ListAutoHandoffQueueByOwner(ctx, ownerUserID)
		if err != nil {
			return false, false, err
		}
		if len(queued) > 0 && queued[0].SessionID != sessionID {
			queuedAhead = true
		}
	} else if s.stores.HandoffRelay != nil {
		guard, gErr := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, sessionID)
		if gErr != nil && !errors.Is(gErr, domain.ErrNotFound) {
			return false, false, gErr
		}
		if gErr == nil && domain.AutoHandoffPaceWaits(guard.LastOwnerAutoAt, now) {
			paceWaits = true
		}
	}
	return paceWaits, queuedAhead, nil
}

func (s *Service) consumeNoticeOrRefuseTx(txCtx context.Context, sessionID int64) error {
	consumed, err := s.stores.AutoHandoffNotices.ConsumeAutoHandoffNotice(txCtx, sessionID)
	if err != nil {
		return err
	}
	if consumed {
		return nil
	}
	_, hErr := s.stores.HandoffCore.GetActiveHandoffBySession(txCtx, sessionID)
	if hErr == nil {
		return domain.Conflict(
			apiv3.CodeHandoffInProgress,
			fmt.Sprintf("Session %d already has an active handoff in progress.", sessionID),
			"A handoff note has already been deposited.",
		)
	}
	if !errors.Is(hErr, domain.ErrNotFound) {
		return hErr
	}
	return domain.NotFound(
		apiv3.CodeNoHandoff,
		fmt.Sprintf("No active handoff was found for session %d.", sessionID),
		"Request a handoff before depositing a handoff note.",
	)
}

func (s *Service) createInTurnNoticeHandoffTx(
	txCtx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	notice domain.AutoHandoffNotice,
	prepData inTurnNoticeDepositPrep,
	note string,
	depositedAt *time.Time,
	dueAt, now time.Time,
) (domain.Handoff, error) {
	ctxUsed := notice.ContextUsed
	thresh := notice.EffectiveThreshold
	ownerID := sess.OwnerUserID
	var waitingSince *time.Time
	if prepData.prep.WaitsForLevels && prepData.prep.WaitCause.Valid() {
		ws := now
		waitingSince = &ws
	}
	created, err := s.stores.HandoffCore.CreateHandoff(txCtx, domain.Handoff{
		SessionID:          sess.ID,
		AgentID:            sess.AgentID,
		State:              domain.HandoffStateNote,
		RequesterKind:      launchapp.RequesterKindOf(actor),
		RequesterAgentID:   prepData.reqAgentID,
		RequesterSessionID: prepData.reqSessionID,
		RequesterHandle:    prepData.handle,
		OwnerUserID:        &ownerID,
		Parameters:         prepData.handoffParams,
		HandoffNote:        note,
		Reason:             prepData.reason,
		RequestedAt:        now,
		DueAt:              &dueAt,
		DepositedAt:        depositedAt,
		TriggerKind:        domain.HandoffTriggerAuto,
		TriggerContext:     &ctxUsed,
		TriggerThreshold:   &thresh,
		WaitCause:          prepData.prep.WaitCause,
		WaitingSince:       waitingSince,
	})
	if err != nil {
		var ref *domain.Refusal
		if errors.As(err, &ref) {
			return domain.Handoff{}, err
		}
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.Conflict(
				apiv3.CodeHandoffInProgress,
				fmt.Sprintf("Session %d already has an active handoff in progress.", sess.ID),
				"Wait for the current handoff to complete or deposit its handoff note.",
			)
		}
		return domain.Handoff{}, err
	}
	return created, nil
}

func (s *Service) launchInTurnNoticeImmediateTx(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	notice domain.AutoHandoffNotice,
	prepData inTurnNoticeDepositPrep,
	trimmed string,
	now time.Time,
) (domain.Handoff, domain.Action, []domain.HandoffTransferredThread, error) {
	var (
		updatedHandoff domain.Handoff
		launchAction   domain.Action
		stageLines     []domain.HandoffTransferredThread
	)
	dueAt := now.Add(domain.HandoffDefaultDelayMinutes * time.Minute)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.consumeNoticeOrRefuseTx(txCtx, sess.ID); err != nil {
			return err
		}
		created, err := s.createInTurnNoticeHandoffTx(txCtx, actor, sess, notice, prepData, "", nil, dueAt, now)
		if err != nil {
			return err
		}
		instruction := buildSuccessorInstruction(prepData.loaded, sess, prepData.handle, trimmed, prepData.prep.Choice, prepData.prep.FallbackCredit, false)
		noteLen := len(trimmed)
		params := newSuccessorLaunchParams(sess, successorLaunch{
			handoffID:     created.ID,
			prep:          prepData.prep,
			brief:         trimmed,
			instruction:   instruction,
			originalRole:  prepData.loaded.OriginalRole,
			originalBrief: prepData.loaded.OriginalBrief,
		})
		params.HandoffNoteLen = &noteLen
		applyHandoffOptionalParams(&params, prepData.prep, 0)
		toolaccountsapp.PopulateActionAccountParams(&params, prepData.targetAccountID, prepData.resolvedProv, prepData.ownerAccounts)
		paramsJSON, _ := json.Marshal(params)
		launchAction, err = s.stores.Launches.CreateAction(txCtx, domain.Action{
			Type:                 domain.ActionTypeSessionSpawn,
			TargetInstallationID: prepData.targetInstID,
			TargetToolAccountID:  prepData.targetAccountID,
			RequesterKind:        launchapp.RequesterKindOf(actor),
			RequesterAgentID:     prepData.reqAgentID,
			RequesterSessionID:   prepData.reqSessionID,
			RequesterHandle:      prepData.handle,
			Depth:                prepData.prep.Depth,
			State:                domain.ActionStateRequested,
			Parameters:           paramsJSON,
			RequestedAt:          now,
		})
		if err != nil {
			return err
		}
		updatedHandoff, err = s.stores.HandoffRelay.UpdateHandoffNoteAndLaunch(txCtx, created.ID, trimmed, launchAction.ID, now)
		if err != nil {
			return err
		}
		stageLines, err = s.postHandoffDepositAndLaunchLinesTx(txCtx, updatedHandoff, sess, launchAction.ID, now)
		if err != nil {
			return err
		}
		if s.stores.AutoHandoffQueue != nil {
			return s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(txCtx, []int64{sess.ID})
		}
		return nil
	})
	if err != nil {
		return domain.Handoff{}, domain.Action{}, nil, err
	}
	return updatedHandoff, launchAction, stageLines, nil
}

func (s *Service) queueInTurnNoticeDepositTx(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	notice domain.AutoHandoffNotice,
	prepData inTurnNoticeDepositPrep,
	trimmed string,
	now time.Time,
) (domain.Handoff, []domain.HandoffTransferredThread, error) {
	var (
		created    domain.Handoff
		stageLines []domain.HandoffTransferredThread
	)
	dueAt := now.Add(15 * time.Minute)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.consumeNoticeOrRefuseTx(txCtx, sess.ID); err != nil {
			return err
		}
		var err error
		created, err = s.createInTurnNoticeHandoffTx(txCtx, actor, sess, notice, prepData, trimmed, &now, dueAt, now)
		if err != nil {
			return err
		}
		stageLines, err = s.postHandoffNoteDepositedLinesTx(txCtx, created, sess, false, now)
		if err != nil {
			return err
		}
		_, err = s.stores.AutoHandoffQueue.EnqueueAutoHandoff(txCtx, sess.ID, sess.OwnerUserID, now)
		return err
	})
	if err != nil {
		return domain.Handoff{}, nil, err
	}
	return created, stageLines, nil
}
