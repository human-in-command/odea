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

type spawnSetup struct {
	Isolation         string                  `json:"isolation"`
	Model             string                  `json:"model"`
	PromptCacheTTL    string                  `json:"prompt_cache_ttl"`
	PromptCacheOrigin apiv3.PromptCacheOrigin `json:"prompt_cache_origin"`
	Reasoning         string                  `json:"reasoning"`
	Tool              string                  `json:"tool"`
}

// A value never stored is empty; a failed read is an error.
func (s *Service) inheritedSetup(ctx context.Context, sess domain.SessionDetail) (model, reasoning, level string, depth int, previous spawnSetup, err error) {
	var launchParams []byte
	depth = 1
	model, reasoning, _, err = s.stores.HandoffInventory.GetSessionHandoffMetadata(ctx, sess.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", "", "", 0, previous, domain.ReadFailed(err)
	}
	prevSpawn, err := s.stores.HandoffInventory.GetSessionLastSpawnAction(ctx, sess.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", "", "", 0, previous, domain.ReadFailed(err)
	}
	if prevSpawn != nil {
		if prevSpawn.Depth > 0 {
			depth = prevSpawn.Depth
		}
		if len(prevSpawn.Parameters) > 0 {
			_ = json.Unmarshal(prevSpawn.Parameters, &previous)
			launchParams = prevSpawn.Parameters
		}
	}
	if model == "" {
		model = strings.TrimSpace(previous.Model)
	}
	if reasoning == "" {
		reasoning = strings.TrimSpace(previous.Reasoning)
	}
	// The level of the launch holds while the session runs the model of that launch.
	level = domain.LaunchLevelKept(domain.InferSessionTool(sess.Adapter, sess.AgentType), model, reasoning, launchParams)
	return model, reasoning, level, depth, previous, nil
}

func (s *Service) CurrentSetup(ctx context.Context, sess domain.SessionDetail) (model, effort string, err error) {
	model, effort, _, _, _, err = s.inheritedSetup(ctx, sess)
	return model, effort, err
}

// A sleep arbitrates and refuses nothing, as it costs nothing: the wake-up arbitrates at the kept level.
func (s *Service) keptSetupHandoff(ctx context.Context, sess domain.SessionDetail) (preparedHandoff, error) {
	tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	model, reasoning, level, depth, previous, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	if level == "" {
		// A sleep launches nothing: without the settings, the level is left to
		// the wake-up, which reads them again.
		levelChoices, levelLegacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
		if err != nil {
			s.deferredLogger().Warn("read failed, carrying on without it",
				slog.String("read", "level settings"),
				slog.Int64("session_id", sess.ID),
				slog.String("error", err.Error()),
			)
		} else if rank := domain.ContinuationRank(tool, model, reasoning, levelChoices, levelLegacy); rank > 0 {
			level = domain.LevelRoles[rank]
		}
	}
	return preparedHandoff{
		Tool:              tool,
		Model:             model,
		Reasoning:         reasoning,
		Level:             level,
		Isolation:         domain.IsolationForSuccessor(previous.Isolation, tool, false),
		PromptCacheTTL:    strings.TrimSpace(previous.PromptCacheTTL),
		PromptCacheOrigin: previous.PromptCacheOrigin,
		CurrentTool:       tool,
		CurrentModel:      model,
		CurrentEffort:     reasoning,
		Depth:             depth,
		TargetAccountID:   sess.ToolAccountID,
	}, nil
}

func (s *Service) wakeHibernatedHandoff(ctx context.Context, handoffID, wakeThreadID int64) (bool, error) {
	now := s.clock.Now().UTC()
	dueAt := now.Add(15 * time.Minute)

	var (
		woken        bool
		sess         domain.SessionDetail
		launchAction domain.Action
		updated      domain.Handoff
		stageLines   []domain.HandoffTransferredThread
	)
	// The brief is read before the transaction: a failed secondary read would
	// abort it.
	sleeping, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if err != nil {
		return false, err
	}
	predecessor, err := s.sessions.GetSessionByID(ctx, sleeping.SessionID)
	if err != nil {
		return false, err
	}
	loaded := s.loadHandoffContext(ctx, predecessor, now)

	replaced, err := s.sessionReplaced(ctx, predecessor.ID)
	if err != nil {
		return false, err
	}
	if replaced {
		s.clearWakeWait(ctx, handoffID)
		return false, nil
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		claimed, claimErr := s.stores.WarmHibernate.ClaimHibernatedHandoffForLaunch(txCtx, handoffID, dueAt)
		if claimErr != nil {
			if errors.Is(claimErr, domain.ErrConflict) {
				// Another concurrent message or wakeup already claimed this handoff.
				return nil
			}
			return claimErr
		}
		loadedSess, sessErr := s.sessions.GetSessionByID(txCtx, claimed.SessionID)
		if sessErr != nil {
			return sessErr
		}
		sess = loadedSess

		handoffParams := readHandoffParameters(claimed.Parameters)
		prep, setupErr := s.wakeSetup(txCtx, sess, claimed, handoffParams)
		if setupErr != nil {
			return setupErr
		}
		action, handoff, lines, launchErr := s.launchWokenSuccessor(txCtx, sess, loaded, claimed, prep, handoffParams, wakeThreadID, now)
		if launchErr != nil {
			return launchErr
		}
		launchAction, updated, stageLines = action, handoff, lines
		woken = true
		return nil
	})
	if err != nil {
		if cause, waiting := domain.WakeWaitCauseOf(err); waiting {
			s.recordWakeWaiting(ctx, sleeping, predecessor, cause, wakeThreadID, now)
		} else {
			s.recordWakeLaunchRefusal(ctx, predecessor, handoffID, wakeThreadID, err, now)
		}
		return false, err
	}
	if !woken {
		return false, nil
	}

	s.resolveLaunchRefusalsForHandoff(ctx, updated.ID, now)
	s.publishHandoffStageLines(ctx, updated.ID, stageLines, now)
	shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
		ActionID:  launchAction.ID,
		HandoffID: updated.ID,
		Type:      launchAction.Type,
	})
	return true, nil
}

func (s *Service) wakeLevelForHandoff(ctx context.Context, sess domain.SessionDetail, storedTool, storedModel, storedReasoning, storedLevel string) (string, error) {
	if rank, ref := domain.ParseLevel(storedLevel); ref == nil && rank > 0 {
		if slug := domain.LevelRoles[domain.LevelOfRank(rank)]; slug != "" {
			return slug, nil
		}
	}
	tool := strings.TrimSpace(storedTool)
	if tool == "" {
		tool = domain.InferSessionTool(sess.Adapter, sess.AgentType)
	}
	model := strings.TrimSpace(storedModel)
	reasoning := strings.TrimSpace(storedReasoning)
	levelChoices, levelLegacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return "", domain.ReadFailed(err)
	}
	var rank int
	if model != "" {
		rank = domain.ContinuationRank(tool, model, reasoning, levelChoices, levelLegacy)
	} else {
		inheritedModel, inheritedReasoning, inheritedLevel, _, _, err := s.inheritedSetup(ctx, sess)
		if err != nil {
			return "", err
		}
		if reasoning == "" {
			reasoning = inheritedReasoning
		}
		rank = domain.SuccessorRank(0, inheritedLevel, tool, inheritedModel, reasoning, levelChoices, levelLegacy)
	}
	if rank > 0 {
		if slug := domain.LevelRoles[rank]; slug != "" {
			return slug, nil
		}
	}
	return domain.LevelRoles[domain.StandardRank], nil
}

// When nothing available serves the wake-up, the error keeps the handoff hibernated.
func (s *Service) wakeSetup(
	ctx context.Context,
	sess domain.SessionDetail,
	claimed domain.Handoff,
	handoffParams handoffParameters,
) (preparedHandoff, error) {
	hasHandoffNote := strings.TrimSpace(claimed.HandoffNote) != ""
	if prep, handled, err := s.wakeExplicitAPIAccountSetup(ctx, sess, handoffParams, hasHandoffNote); handled {
		if err != nil {
			return prep, err
		}
		if prep, err = s.boundedKeptSetup(ctx, sess, claimed, handoffParams, prep); err != nil {
			return prep, err
		}
		if _, err = s.departBelowMax(ctx, sess, claimed, handoffParams, true, &prep, handoffParams.TriedTools); err != nil {
			return prep, err
		}
		if err = s.verifyWakeMajor(ctx, sess, hasHandoffNote, &prep); err != nil {
			return prep, err
		}
		return prep, nil
	}
	storedTool, storedModel := handoffParams.Tool, handoffParams.Model
	storedReasoning, storedLevel := handoffParams.Reasoning, handoffParams.Level
	storedFallback := handoffParams.FallbackCredit

	wakeLevel, err := s.wakeLevelForHandoff(ctx, sess, storedTool, storedModel, storedReasoning, storedLevel)
	if err != nil {
		return preparedHandoff{}, err
	}
	allowFallback := domain.HandoffAllowsToolFallback(claimed.TriggerKind, handoffParams.Choice, handoffParams.ToolNamed, handoffParams.ToolAccountID)
	var isLowered bool
	prep, _, err := prepareWithToolFallback(handoffParams.TriedTools, domain.InferSessionTool(sess.Adapter, sess.AgentType), allowFallback, func(tried []string) (preparedHandoff, error) {
		cand, lowered, candErr := s.tryWakeSetupCandidate(ctx, sess, claimed, handoffParams, wakeLevel, hasHandoffNote, tried)
		if candErr == nil {
			isLowered = lowered
		}
		return cand, candErr
	})
	if err != nil {
		return preparedHandoff{}, err
	}
	if err := s.settlePromptCache(ctx, sess, &prep, handoffParams); err != nil {
		return preparedHandoff{}, err
	}
	if storedFallback {
		prep.FallbackCredit = true
	}
	if prep.Arbitrated {
		prep.LaunchChoice = domain.ChoiceOdea
	} else {
		prep.LaunchChoice = domain.ChoiceOf(handoffParams.Choice)
	}
	if prep.LevelFallback == nil && !isLowered {
		prep.LevelFallback = handoffParams.levelFallback()
		if prep.Choice != nil {
			prep.Choice.Fallback = prep.LevelFallback
		}
	}
	return prep, nil
}

func (s *Service) tryWakeSetupCandidate(
	ctx context.Context,
	sess domain.SessionDetail,
	claimed domain.Handoff,
	handoffParams handoffParameters,
	wakeLevel string,
	hasHandoffNote bool,
	tried []string,
) (preparedHandoff, bool, error) {
	cand, pErr := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Level:           wakeLevel,
		PromptCacheTTL:  reprepareCacheRequest(handoffParams.PromptCacheTTL),
		Reason:          claimed.Reason,
		TriggerKind:     claimed.TriggerKind,
		UnknownRank:     domain.StandardRank,
		SetupByOdea:     !handoffParams.RequesterNamed,
		OwnerChose:      handoffParams.ownerChose(claimed),
		WakeCreditWait:  true,
		HibernationWake: true,
		HasHandoffNote:  hasHandoffNote,
		TriedTools:      tried,
	})
	if pErr != nil {
		return cand, false, pErr
	}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}
	if err := s.checkWakeCandidateAvailability(ctx, opActor, sess, wakeLevel, cand); err != nil {
		return cand, false, err
	}
	isLowered, err := s.departBelowMax(ctx, sess, claimed, handoffParams, true, &cand, tried)
	if err != nil {
		return cand, false, err
	}
	if err := s.verifyWakeMajor(ctx, sess, hasHandoffNote, &cand); err != nil {
		return cand, isLowered, err
	}
	if err := s.checkHandoffToolNotSuspended(ctx, sess, cand.Tool); err != nil {
		return cand, isLowered, err
	}
	if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, cand.Tool); err != nil {
		return cand, isLowered, err
	}
	if targetMajor, consent, cErr := s.handoffSetupRefusal(ctx, opActor.Kind, sess, cand.Tool); cErr != nil {
		return cand, isLowered, cErr
	} else if consent != nil && !wakePinnedMajorAlreadyVerified(sess, cand, consent) {
		return cand, isLowered, consent
	} else if consent == nil && cand.TargetMajor == "" {
		cand.TargetMajor = targetMajor
	}
	return cand, isLowered, nil
}

func wakePinnedMajorAlreadyVerified(sess domain.SessionDetail, cand preparedHandoff, ref *domain.Refusal) bool {
	if ref == nil || ref.Code != apiv3.CodeUntestedMajorVersion {
		return false
	}
	pinned := strings.TrimSpace(sess.ToolVersionMajor)
	if pinned == "" || cand.TargetMajor != pinned {
		return false
	}
	currentTool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	return strings.EqualFold(domain.NormalizeToolAlias(cand.Tool), domain.NormalizeToolAlias(currentTool))
}

func (s *Service) checkWakeCandidateAvailability(
	ctx context.Context,
	opActor domain.Actor,
	sess domain.SessionDetail,
	wakeLevel string,
	cand preparedHandoff,
) error {
	if sess.OwnerUserID <= 0 {
		return nil
	}
	if !cand.Arbitrated {
		if cand.ArbitratedCreditBlocked {
			if cand.Tool != "" {
				if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, cand.Tool); err != nil {
					return err
				}
			}
			return &domain.WakeWaitError{
				Cause:  wakeWaitCauseForSeat(cand.SeatBounded),
				Detail: fmt.Sprintf("no model available for session %d at level %s: subscriptions are paused on credit", sess.ID, wakeLevel),
			}
		}
		return fmt.Errorf("no model available for session %d at level %s: %w", sess.ID, wakeLevel, domain.ErrConflict)
	}
	if cand.ArbitratedSaturated {
		if cand.Tool != "" {
			if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, cand.Tool); err != nil {
				return err
			}
		}
		detail := fmt.Sprintf("all subscriptions for session %d at level %s are out of credit", sess.ID, wakeLevel)
		if cand.ArbitratedSaturatedReason != "" {
			detail = fmt.Sprintf("nothing available for session %d at level %s: %s", sess.ID, wakeLevel, cand.ArbitratedSaturatedReason)
		}
		return &domain.WakeWaitError{
			Cause:  wakeWaitCauseForSeat(cand.SeatBounded),
			Detail: detail,
		}
	}
	return nil
}

func (s *Service) launchWokenSuccessor(
	ctx context.Context,
	sess domain.SessionDetail,
	loaded shared.HandoffContext,
	claimed domain.Handoff,
	prep preparedHandoff,
	handoffParams handoffParameters,
	wakeThreadID int64,
	now time.Time,
) (domain.Action, domain.Handoff, []domain.HandoffTransferredThread, error) {
	if iso := strings.TrimSpace(handoffParams.Isolation); iso != "" && prep.Isolation == "" {
		if !prep.ToolChanged || domain.ToolSupportsIsolation(prep.Tool) {
			prep.Isolation = iso
		}
	}
	requesterLabel := strings.TrimSpace(claimed.RequesterHandle)
	if requesterLabel == "" {
		requesterLabel = sess.Handle()
	}
	note := strings.TrimSpace(claimed.HandoffNote)
	instruction := buildSuccessorInstruction(loaded, sess, requesterLabel, note, prep.Choice, prep.FallbackCredit, true)

	originalRole, originalBrief := loaded.OriginalRole, loaded.OriginalBrief
	noteLen := len(note)
	params := newSuccessorLaunchParams(sess, successorLaunch{
		handoffID: claimed.ID, prep: prep, brief: note, instruction: instruction,
		originalRole: originalRole, originalBrief: originalBrief,
	})
	params.HandoffNoteLen = &noteLen
	applyHandoffOptionalParams(&params, prep, handoffParams.ApprovedBy)
	var originThreadID *int64
	tid := wakeThreadID
	if tid <= 0 {
		tid = handoffParams.ThreadID
	}
	if tid > 0 {
		params.ThreadID = &tid
		originThreadID = &tid
	}
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(ctx, sess, prep)
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	toolaccountsapp.PopulateActionAccountParams(&params, targetAccountID, resolvedProv, ownerAccounts)
	paramsJSON, _ := json.Marshal(params)

	launchAction, err := s.stores.Launches.CreateAction(ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetSessionID:      nil,
		TargetInstallationID: targetInstID,
		TargetToolAccountID:  targetAccountID,
		RequesterKind:        "operator",
		RequesterHandle:      requesterLabel,
		OriginThreadID:       originThreadID,
		Depth:                prep.Depth,
		State:                domain.ActionStateRequested,
		Parameters:           paramsJSON,
		RequestedAt:          now,
	})
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	updated, err := s.stores.WarmHibernate.SetHandoffLaunchAction(ctx, claimed.ID, launchAction.ID)
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	stageLines, err := s.postHandoffLaunchRequestedLinesTx(ctx, updated, sess, launchAction.ID, now)
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	return launchAction, updated, stageLines, nil
}
