package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type rejectedHandoffContext struct {
	handoff       domain.Handoff
	sess          domain.SessionDetail
	loaded        shared.HandoffContext
	handoffParams handoffParameters
	actionParams  apiv3.SpawnParameters
	tried         []string
	allowFallback bool
	threadID      int64
}

func (s *Service) loadRejectedHandoffContext(ctx context.Context, handoffID, rejectedActionID int64, now time.Time) (rejectedHandoffContext, bool, error) {
	handoff, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return rejectedHandoffContext{}, false, nil
		}
		return rejectedHandoffContext{}, false, err
	}
	if handoff.State != domain.HandoffStateLaunch || handoff.ActionID == nil || *handoff.ActionID != rejectedActionID {
		return rejectedHandoffContext{}, false, nil
	}
	sess, err := s.sessions.GetSessionByID(ctx, handoff.SessionID)
	if err != nil {
		return rejectedHandoffContext{}, false, err
	}
	loaded := s.loadHandoffContext(ctx, sess, now)
	handoffParams := readHandoffParameters(handoff.Parameters)
	var actionParams apiv3.SpawnParameters
	var rejectedTool string
	var threadID int64
	if s.stores.Actions != nil {
		if act, actErr := s.stores.Actions.GetActionByID(ctx, rejectedActionID); actErr == nil {
			actionParams, _ = apiv3.DecodeActionParameters[apiv3.SpawnParameters](act.Parameters)
			rejectedTool = actionParams.Tool
			if actionParams.ThreadID != nil && *actionParams.ThreadID > 0 {
				threadID = *actionParams.ThreadID
			} else if act.OriginThreadID != nil && *act.OriginThreadID > 0 {
				threadID = *act.OriginThreadID
			}
		} else {
			s.deferredLogger().Warn("read rejected handoff action failed; falling back to handoff params",
				slog.Int64("handoff_id", handoffID),
				slog.Int64("action_id", rejectedActionID),
				slog.String("error", actErr.Error()),
			)
		}
	}
	if rejectedTool == "" {
		rejectedTool = handoffParams.Tool
	}
	if threadID <= 0 {
		threadID = handoffParams.ThreadID
	}
	tried := mergeTriedTools(handoffParams.TriedTools, actionParams.TriedTools, []string{rejectedTool})
	allowFallback := domain.HandoffAllowsToolFallback(handoff.TriggerKind, handoffParams.Choice, handoffParams.ToolNamed, handoffParams.ToolAccountID)
	return rejectedHandoffContext{
		handoff:       handoff,
		sess:          sess,
		loaded:        loaded,
		handoffParams: handoffParams,
		actionParams:  actionParams,
		tried:         tried,
		allowFallback: allowFallback,
		threadID:      threadID,
	}, true, nil
}

func (s *Service) RetryRejectedHandoffLaunch(ctx context.Context, handoffID, rejectedActionID int64, reasonCode, reason string) (bool, error) {
	if s == nil || s.stores.LaunchFallback == nil || handoffID <= 0 || rejectedActionID <= 0 {
		return false, nil
	}
	now := s.clock.Now().UTC()
	rctx, ok, err := s.loadRejectedHandoffContext(ctx, handoffID, rejectedActionID, now)
	if err != nil || !ok {
		return false, err
	}
	var (
		handled       bool
		retriedAction *domain.Action
		updatedID     int64
	)
	txErr := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		handled, retriedAction, updatedID, err = s.retryRejectedHandoffLaunchTx(txCtx, rctx, handoffID, rejectedActionID, reasonCode, reason, now)
		return err
	})
	if txErr != nil {
		return false, txErr
	}
	if retriedAction != nil {
		shared.PublishMachineWake(ctx, s.bus, s.clock, rctx.sess.MachineID, domain.LiveActionRequested{
			ActionID:  retriedAction.ID,
			HandoffID: updatedID,
			Type:      retriedAction.Type,
		})
	}
	return handled, nil
}

func (s *Service) retryRejectedHandoffLaunchTx(
	txCtx context.Context,
	rctx rejectedHandoffContext,
	handoffID, rejectedActionID int64,
	reasonCode, reason string,
	now time.Time,
) (bool, *domain.Action, int64, error) {
	claimed, lockErr := s.stores.LaunchFallback.GetHandoffForLaunchRetry(txCtx, handoffID, rejectedActionID)
	if lockErr != nil {
		if errors.Is(lockErr, domain.ErrConflict) {
			return false, nil, 0, nil
		}
		return false, nil, 0, lockErr
	}
	rctx = refreshRejectedHandoffContext(rctx, claimed)
	if rctx.allowFallback {
		prep, tried, prepErr := s.prepareRejectedHandoffFallback(txCtx, rctx, claimed)
		if prepErr == nil && strings.TrimSpace(prep.Tool) != "" && !toolAlreadyTried(rctx.tried, prep.Tool) {
			act, repErr := s.repointHandoffToNextToolTx(txCtx, rctx, claimed, rejectedActionID, prep, tried, now)
			if repErr != nil {
				return false, nil, 0, repErr
			}
			return true, &act, claimed.ID, nil
		}
		if errors.Is(prepErr, domain.ErrUnavailable) {
			return false, nil, 0, prepErr
		}
		if len(tried) > len(rctx.tried) {
			rctx.tried = tried
		}
	}
	if claimed.TriggerKind == domain.HandoffTriggerHibernate {
		if err := s.restoreHibernatedOnRefusalTx(txCtx, rctx, claimed, rejectedActionID, reasonCode, reason, now); err != nil {
			return false, nil, 0, err
		}
		return true, nil, 0, nil
	}
	if err := s.abandonRelayOnRefusalTx(txCtx, rctx, claimed, reason, now); err != nil {
		return false, nil, 0, err
	}
	return true, nil, 0, nil
}

func refreshRejectedHandoffContext(rctx rejectedHandoffContext, claimed domain.Handoff) rejectedHandoffContext {
	rctx.handoff = claimed
	rctx.handoffParams = readHandoffParameters(claimed.Parameters)
	rejectedTool := rctx.actionParams.Tool
	if rejectedTool == "" {
		rejectedTool = rctx.handoffParams.Tool
	}
	if rctx.threadID <= 0 {
		rctx.threadID = rctx.handoffParams.ThreadID
	}
	rctx.tried = mergeTriedTools(rctx.handoffParams.TriedTools, rctx.actionParams.TriedTools, []string{rejectedTool})
	rctx.allowFallback = domain.HandoffAllowsToolFallback(
		claimed.TriggerKind,
		rctx.handoffParams.Choice,
		rctx.handoffParams.ToolNamed,
		rctx.handoffParams.ToolAccountID,
	)
	return rctx
}

func (s *Service) prepareRejectedHandoffFallback(ctx context.Context, rctx rejectedHandoffContext, claimed domain.Handoff) (preparedHandoff, []string, error) {
	if claimed.TriggerKind == domain.HandoffTriggerHibernate {
		wakeParams := rctx.handoffParams
		wakeParams.TriedTools = rctx.tried
		prep, err := s.wakeSetup(ctx, rctx.sess, claimed, wakeParams)
		if err != nil {
			return preparedHandoff{}, mergeTriedTools(rctx.tried, triedToolsFromError(err)), err
		}
		return prep, mergeTriedTools(rctx.tried, prep.TriedTools), nil
	}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: rctx.sess.OwnerUserID}
	return prepareWithToolFallback(rctx.tried, "", true, func(tried []string) (preparedHandoff, error) {
		prep, err := s.prepareHandoffLaunch(ctx, rctx.sess, RequestHandoffInput{
			Level:          rctx.handoffParams.Level,
			PromptCacheTTL: reprepareCacheRequest(rctx.handoffParams.PromptCacheTTL),
			Reason:         claimed.Reason,
			TriggerKind:    claimed.TriggerKind,
			UnknownRank:    domain.StandardRank,
			SetupByOdea:    !rctx.handoffParams.RequesterNamed,
			OwnerChose:     rctx.handoffParams.ownerChose(claimed),
			TriedTools:     tried,
		})
		if err != nil {
			return prep, err
		}
		if _, err := s.departBelowMax(ctx, rctx.sess, claimed, rctx.handoffParams, false, &prep, tried); err != nil {
			return prep, err
		}
		if err := s.checkHandoffToolNotSuspended(ctx, rctx.sess, prep.Tool); err != nil {
			return prep, err
		}
		if err := s.checkHandoffRepositoryApproved(ctx, opActor, rctx.sess, prep.Tool); err != nil {
			return prep, err
		}
		if targetMajor, consent, cErr := s.handoffSetupRefusal(ctx, opActor.Kind, rctx.sess, prep.Tool); cErr != nil {
			return prep, cErr
		} else if consent != nil {
			return prep, depositRefusal(consent, opActor.Kind)
		} else if prep.TargetMajor == "" {
			prep.TargetMajor = targetMajor
		}
		if err := s.settlePromptCache(ctx, rctx.sess, &prep, rctx.handoffParams); err != nil {
			return prep, err
		}
		prep.LaunchChoice = domain.ChoiceOdea
		return prep, nil
	})
}

func (s *Service) repointHandoffToNextToolTx(
	txCtx context.Context,
	rctx rejectedHandoffContext,
	claimed domain.Handoff,
	rejectedActionID int64,
	prep preparedHandoff,
	tried []string,
	now time.Time,
) (domain.Action, error) {
	prep.TriedTools = tried
	prep.LaunchChoice = domain.ChoiceOdea
	if iso := strings.TrimSpace(rctx.handoffParams.Isolation); iso != "" && prep.Isolation == "" {
		if !prep.ToolChanged || domain.ToolSupportsIsolation(prep.Tool) {
			prep.Isolation = iso
		}
	}
	requesterLabel := strings.TrimSpace(claimed.RequesterHandle)
	if requesterLabel == "" {
		requesterLabel = rctx.sess.Handle()
	}
	note := strings.TrimSpace(claimed.HandoffNote)
	isHibernate := claimed.TriggerKind == domain.HandoffTriggerHibernate
	instruction := buildSuccessorInstruction(rctx.loaded, rctx.sess, requesterLabel, note, prep.Choice, prep.FallbackCredit, isHibernate)
	noteLen := len(note)
	params := newSuccessorLaunchParams(rctx.sess, successorLaunch{
		handoffID: claimed.ID, prep: prep, brief: note, instruction: instruction,
		originalRole: rctx.loaded.OriginalRole, originalBrief: rctx.loaded.OriginalBrief,
	})
	params.HandoffNoteLen = &noteLen
	applyHandoffOptionalParams(&params, prep, rctx.handoffParams.ApprovedBy)
	var originThreadID *int64
	if rctx.threadID > 0 {
		tid := rctx.threadID
		params.ThreadID = &tid
		originThreadID = &tid
	}
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(txCtx, rctx.sess, prep)
	if err != nil {
		return domain.Action{}, err
	}
	toolaccountsapp.PopulateActionAccountParams(&params, targetAccountID, resolvedProv, ownerAccounts)
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return domain.Action{}, fmt.Errorf("marshal retry spawn params: %w", err)
	}
	reqKind := claimed.RequesterKind
	if reqKind == "" {
		reqKind = domain.RequesterKindOperator
	}
	parentID := rejectedActionID
	act, err := s.stores.Launches.CreateAction(txCtx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: targetInstID,
		TargetToolAccountID:  targetAccountID,
		RequesterKind:        reqKind,
		RequesterAgentID:     claimed.RequesterAgentID,
		RequesterSessionID:   claimed.RequesterSessionID,
		RequesterHandle:      requesterLabel,
		OriginThreadID:       originThreadID,
		ParentActionID:       &parentID,
		Depth:                prep.Depth,
		State:                domain.ActionStateRequested,
		Parameters:           paramsJSON,
		RequestedAt:          now,
	})
	if err != nil {
		return domain.Action{}, err
	}
	nextParams := rctx.handoffParams
	nextParams.Tool = prep.Tool
	nextParams.Model = prep.Model
	nextParams.Reasoning = prep.Reasoning
	nextParams.Provider = prep.Provider
	nextParams.PromptCacheTTL = storedHandoffPromptCacheTTL(rctx.handoffParams.PromptCacheTTL, prep.PromptCacheTTL)
	nextParams.PromptCacheOrigin = prep.PromptCacheOrigin
	nextParams.Choice = domain.ChoiceOdea
	nextParams.ToolChanged = prep.ToolChanged
	nextParams.TriedTools = tried
	if targetAccountID != nil && *targetAccountID > 0 {
		nextParams.ToolAccountID = *targetAccountID
	} else {
		nextParams.ToolAccountID = 0
	}
	nextParamsJSON, err := json.Marshal(nextParams)
	if err != nil {
		return domain.Action{}, fmt.Errorf("marshal repointed handoff params: %w", err)
	}
	if _, err := s.stores.LaunchFallback.RepointHandoffFallbackLaunch(txCtx, claimed.ID, act.ID, nextParamsJSON, now.Add(15*time.Minute)); err != nil {
		return domain.Action{}, err
	}
	return act, nil
}

func (s *Service) restoreHibernatedOnRefusalTx(
	txCtx context.Context,
	rctx rejectedHandoffContext,
	claimed domain.Handoff,
	rejectedActionID int64,
	reasonCode, reason string,
	now time.Time,
) error {
	restoredParams := rctx.handoffParams
	restoredParams.TriedTools = nil
	restoredJSON, err := json.Marshal(restoredParams)
	if err != nil {
		return fmt.Errorf("marshal restored hibernate params: %w", err)
	}
	if _, err := s.stores.LaunchFallback.RestoreHibernatedHandoff(txCtx, claimed.ID, restoredJSON); err != nil {
		return err
	}
	if s.stores.LaunchRefusals == nil || rctx.sess.OwnerUserID <= 0 || rctx.sess.MachineID <= 0 {
		return nil
	}
	sid := rctx.sess.ID
	hid := claimed.ID
	aid := rejectedActionID
	var tid *int64
	if rctx.threadID > 0 {
		v := rctx.threadID
		tid = &v
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Warm hibernation wake-up was refused by the machine on all eligible tools."
	}
	_, err = s.stores.LaunchRefusals.RecordLaunchRefusal(txCtx, domain.LaunchRefusal{
		OwnerUserID: rctx.sess.OwnerUserID,
		Kind:        domain.LaunchRefusalKindHibernateWake,
		MachineID:   rctx.sess.MachineID,
		SessionID:   &sid,
		HandoffID:   &hid,
		ActionID:    &aid,
		ThreadID:    tid,
		Repo:        rctx.sess.Repo,
		ReasonCode:  strings.TrimSpace(reasonCode),
		Reason:      reason,
		TriedTools:  rctx.tried,
		OccurredAt:  now,
	})
	return err
}

func (s *Service) abandonRelayOnRefusalTx(
	txCtx context.Context,
	rctx rejectedHandoffContext,
	claimed domain.Handoff,
	reason string,
	now time.Time,
) error {
	abandonedParams := rctx.handoffParams
	abandonedParams.TriedTools = rctx.tried
	if abandonedJSON, err := json.Marshal(abandonedParams); err == nil {
		if upErr := s.stores.LaunchFallback.UpdateHandoffParameters(txCtx, claimed.ID, abandonedJSON); upErr != nil {
			return upErr
		}
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Successor launch was refused by the machine."
	}
	abandoned, err := s.stores.Handoffs.AbandonHandoff(txCtx, claimed.ID, domain.HandoffAbandonLaunchRefused, reason, now)
	if err != nil {
		return err
	}
	if abandoned && rctx.sess.EndedAt == nil {
		oid := rctx.sess.ID
		_, err = s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, rctx.sess.AgentID, &oid, domain.BreadcrumbKindSignal, domain.HandoffLineAbandoned(claimed.ID, reason), now)
	}
	return err
}
