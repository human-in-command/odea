package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

const expiredHandoffRescueNote = domain.ExpiredHandoffRescueNote

type ExpiredHandoffRescuer interface {
	RescueExpiredHandoff(ctx context.Context, handoffID int64) (bool, error)
}

// It returns false without error on guard mismatch or lost race.
func (s *Service) RescueExpiredHandoff(ctx context.Context, handoffID int64) (bool, error) {
	handoff, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, domain.ReadFailed(err)
	}
	now := s.clock.Now().UTC()
	if handoff.State != domain.HandoffStateNote ||
		handoff.TriggerKind == domain.HandoffTriggerHibernate || handoff.DepositedAt != nil ||
		handoff.DueAt == nil || handoff.DueAt.After(now) {
		return false, nil
	}
	sess, err := s.sessions.GetSessionByID(ctx, handoff.SessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, domain.ReadFailed(err)
	}
	if sess.EndedAt != nil {
		return false, nil
	}
	if dropped, err := s.cancelIfReplaced(ctx, sess.ID, now); err != nil || dropped {
		return false, err
	}
	handoffParams := readHandoffParameters(handoff.Parameters)
	prep, err := s.rescueHandoffSetup(ctx, sess, handoff, handoffParams)
	if errors.Is(err, domain.ErrOutsideLevels) {
		s.signalLongWait(ctx, sess, handoff, domain.HandoffWaitCauseOf(err), now)
	}
	if err != nil {
		return false, err
	}
	instruction := s.rescueNoteExpiredInstruction(ctx, sess, handoff, prep, now)
	launchAction, updatedHandoff, stageLines, err := s.launchRescuedSuccessor(ctx, sess, handoff, handoffParams, prep, instruction, now)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			// The predecessor deposited its note first: the rescue lost.
			return false, nil
		}
		return false, err
	}
	s.publishHandoffStageLines(ctx, updatedHandoff.ID, stageLines, now)
	shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
		ActionID:  launchAction.ID,
		HandoffID: updatedHandoff.ID,
		Type:      launchAction.Type,
	})
	return true, nil
}

func (s *Service) rescueHandoffSetup(
	ctx context.Context,
	sess domain.SessionDetail,
	handoff domain.Handoff,
	handoffParams handoffParameters,
) (preparedHandoff, error) {
	storedTool, storedModel := handoffParams.Tool, handoffParams.Model
	storedReasoning, storedLevel := handoffParams.Reasoning, handoffParams.Level

	storedAccountID, err := s.storedHandoffAccount(ctx, sess, handoffParams)
	if err != nil {
		return preparedHandoff{}, err
	}
	prep, isRechosen, prepErr := s.replayHandoffLaunch(ctx, sess, handoffParams, RequestHandoffInput{
		ToolAccountID:  storedAccountID,
		Tool:           storedTool,
		Model:          storedModel,
		Reasoning:      storedReasoning,
		Level:          storedLevel,
		PromptCacheTTL: reprepareCacheRequest(handoffParams.PromptCacheTTL),
		Reason:         handoff.Reason,
		TriggerKind:    handoff.TriggerKind,
		SetupByOdea:    !handoffParams.RequesterNamed,
		OwnerChose:     handoffParams.ownerChose(handoff),
	})
	if stopsPreparation(prepErr) {
		return preparedHandoff{}, prepErr
	}
	if prepErr != nil {
		prep = preparedHandoff{
			Tool:      strings.TrimSpace(storedTool),
			Model:     strings.TrimSpace(storedModel),
			Reasoning: strings.TrimSpace(storedReasoning),
			Level:     strings.TrimSpace(storedLevel),
			Depth:     1,
		}
		if prep.Tool == "" {
			prep.Tool = domain.InferSessionTool(sess.Adapter, sess.AgentType)
		}
		project, err := s.loadHandoffProject(ctx, sess)
		if err != nil {
			return preparedHandoff{}, err
		}
		if err := project.check(prep.Tool, prep.Model); err != nil {
			return preparedHandoff{}, err
		}
		prep.Project = project
		if prep, err = s.boundedKeptSetup(ctx, sess, handoff, handoffParams, prep); err != nil {
			return preparedHandoff{}, err
		}
	}
	prep.LaunchChoice = domain.ChoiceOf(handoffParams.Choice)
	if prep.TargetAccountID == nil && handoffParams.ToolAccountID > 0 {
		id := handoffParams.ToolAccountID
		prep.TargetAccountID = &id
	}
	rearbitrated, err := s.rearbitrateSetAsideChoice(ctx, sess, handoff, &prep, handoffParams, storedLevel)
	if err != nil {
		return preparedHandoff{}, err
	}
	isLowered, err := s.departBelowMax(ctx, sess, handoff, handoffParams, false, &prep, handoffParams.TriedTools)
	if err != nil {
		return preparedHandoff{}, err
	}
	if !rearbitrated && !isLowered {
		prep.keepStoredFallback(handoffParams, isRechosen)
		if prep.Choice != nil {
			prep.Choice.Fallback = prep.LevelFallback
		}
	}
	if err := s.checkHandoffToolNotSuspended(ctx, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}
	if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	if err := s.settlePromptCache(ctx, sess, &prep, handoffParams); err != nil {
		return preparedHandoff{}, err
	}
	if iso := strings.TrimSpace(handoffParams.Isolation); iso != "" && prep.Isolation == "" &&
		(!prep.ToolChanged || domain.ToolSupportsIsolation(prep.Tool)) {
		prep.Isolation = iso
	}
	targetMajor, consent, err := s.handoffSetupRefusal(ctx, domain.ActorOperator, sess, prep.Tool)
	if err != nil {
		return preparedHandoff{}, err
	}
	if consent != nil {
		return preparedHandoff{}, consent
	}
	if prep.TargetMajor == "" {
		prep.TargetMajor = targetMajor
	}
	return prep, nil
}

func (s *Service) rescueNoteExpiredInstruction(
	ctx context.Context,
	sess domain.SessionDetail,
	handoff domain.Handoff,
	prep preparedHandoff,
	now time.Time,
) string {
	requesterLabel := strings.TrimSpace(handoff.RequesterHandle)
	if requesterLabel == "" {
		requesterLabel = "Odea"
	}
	loaded := s.loadHandoffContext(ctx, sess, now)
	return buildEmergencySuccessorInstruction(loaded, sess, requesterLabel, prep.Choice, domain.UnavailableCauseNoteExpired, true)
}

func (s *Service) launchRescuedSuccessor(
	ctx context.Context,
	sess domain.SessionDetail,
	handoff domain.Handoff,
	handoffParams handoffParameters,
	prep preparedHandoff,
	instruction string,
	now time.Time,
) (domain.Action, domain.Handoff, []domain.HandoffTransferredThread, error) {
	originalRole, originalBrief := s.resolveHandoffOriginalContext(ctx, sess)
	noteLen := len(expiredHandoffRescueNote)
	params := newSuccessorLaunchParams(sess, successorLaunch{
		handoffID: handoff.ID, prep: prep, brief: expiredHandoffRescueNote, instruction: instruction,
		originalRole: originalRole, originalBrief: originalBrief,
	})
	params.HandoffNoteLen = &noteLen
	applyHandoffOptionalParams(&params, prep, handoffParams.ApprovedBy)
	var originThreadID *int64
	if tid := handoffParams.ThreadID; tid > 0 {
		params.ThreadID = &tid
		originThreadID = &tid
	}
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(ctx, sess, prep)
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	toolaccountsapp.PopulateActionAccountParams(&params, targetAccountID, resolvedProv, ownerAccounts)
	paramsJSON, _ := json.Marshal(params)

	var launchAction domain.Action
	var updatedHandoff domain.Handoff
	var stageLines []domain.HandoffTransferredThread
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		launchAction, txErr = s.stores.Launches.CreateAction(txCtx, domain.Action{
			Type:                 domain.ActionTypeSessionSpawn,
			TargetInstallationID: targetInstID,
			TargetToolAccountID:  targetAccountID,
			RequesterKind:        launchapp.RequesterKindOf(domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}),
			RequesterHandle:      "Odea",
			OriginThreadID:       originThreadID,
			Depth:                prep.Depth,
			State:                domain.ActionStateRequested,
			Parameters:           paramsJSON,
			RequestedAt:          now,
		})
		if txErr != nil {
			return txErr
		}
		updatedHandoff, txErr = s.stores.HandoffRelay.UpdateHandoffNoteAndLaunch(txCtx, handoff.ID, expiredHandoffRescueNote, launchAction.ID, now)
		if txErr != nil {
			return txErr
		}
		stageLines, txErr = s.postHandoffDepositAndLaunchLinesTx(txCtx, updatedHandoff, sess, launchAction.ID, now)
		return txErr
	})
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	return launchAction, updatedHandoff, stageLines, nil
}
