package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

// Warm hibernation: the setup a sleeping session keeps and the launch of its
// wake-up. Which handoffs wake is in handoff_wake.go.

type spawnSetup struct {
	Isolation         string                  `json:"isolation"`
	Model             string                  `json:"model"`
	PromptCacheTTL    string                  `json:"prompt_cache_ttl"`
	PromptCacheOrigin apiv3.PromptCacheOrigin `json:"prompt_cache_origin"`
	Reasoning         string                  `json:"reasoning"`
	Tool              string                  `json:"tool"`
}

// inheritedSetup returns what a session runs on: its model, effort and level,
// with the depth of its launch chain and the parameters of its last launch. A
// value never stored is empty; a failed read is an error.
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

// keptSetupHandoff is the setup a warm hibernation keeps for its wake-up: the
// tool, model, effort and level the session runs on (deducing the level from
// the running model when the launch had none). It arbitrates nothing and refuses
// nothing: a sleep costs nothing, and the wake-up arbitrates at that level.
func (s *Service) keptSetupHandoff(ctx context.Context, sess domain.SessionDetail) (preparedHandoff, error) {
	tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	model, reasoning, level, depth, previous, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	if level == "" {
		// A sleep launches nothing: without the settings, the level is left to
		// the wake-up, which reads them again.
		levelChoices, levelLegacy, err := s.levelConfigOf(ctx, sess.OwnerUserID)
		if err != nil {
			s.warnRead("level settings", sess.ID, err)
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
		return false, err
	}
	if !woken {
		return false, nil
	}

	s.publishHandoffStageLines(ctx, updated.ID, stageLines, now)
	s.publishMachineWake(ctx, sess.MachineID, domain.LiveActionRequested{
		ActionID:  launchAction.ID,
		HandoffID: updated.ID,
		Type:      launchAction.Type,
	})
	return true, nil
}

// wakeLevelForHandoff returns the level a woken handoff arbitrates at: the
// stored level when set, else deduced from the stored (or session) model, or
// standard when the model is unknown.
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
	levelChoices, levelLegacy, err := s.levelConfigOf(ctx, sess.OwnerUserID)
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

// wakeSetup decides the setup a woken handoff launches with by arbitrating at
// the stored level (deduced from the model when empty, standard when unknown)
// through the same path as an automatic handoff. When nothing available serves
// the wake-up, it returns an error so the handoff stays hibernated.
func (s *Service) wakeSetup(
	ctx context.Context,
	sess domain.SessionDetail,
	claimed domain.Handoff,
	handoffParams handoffParameters,
) (preparedHandoff, error) {
	if prep, handled, err := s.wakeExplicitAPIAccountSetup(ctx, sess, handoffParams); handled {
		return prep, err
	}
	storedTool, storedModel := handoffParams.Tool, handoffParams.Model
	storedReasoning, storedLevel := handoffParams.Reasoning, handoffParams.Level
	storedFallback := handoffParams.FallbackCredit

	wakeLevel, err := s.wakeLevelForHandoff(ctx, sess, storedTool, storedModel, storedReasoning, storedLevel)
	if err != nil {
		return preparedHandoff{}, err
	}
	prep, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Level:          wakeLevel,
		PromptCacheTTL: reprepareCacheRequest(handoffParams.PromptCacheTTL),
		Reason:         claimed.Reason,
		TriggerKind:    claimed.TriggerKind,
		UnknownRank:    domain.StandardRank,
	})
	if err != nil {
		return preparedHandoff{}, err
	}
	if sess.OwnerUserID > 0 {
		if !prep.Arbitrated {
			return preparedHandoff{}, fmt.Errorf("no model available for session %d at level %s: %w", sess.ID, wakeLevel, domain.ErrConflict)
		}
		if prep.ArbitratedSaturated {
			if prep.ArbitratedSaturatedReason != "" {
				return preparedHandoff{}, fmt.Errorf("nothing available for session %d at level %s: %s: %w", sess.ID, wakeLevel, prep.ArbitratedSaturatedReason, domain.ErrConflict)
			}
			return preparedHandoff{}, fmt.Errorf("all subscriptions for session %d at level %s are out of credit: %w", sess.ID, wakeLevel, domain.ErrConflict)
		}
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
	if prep.LevelFallback == nil {
		prep.LevelFallback = handoffParams.levelFallback()
		if prep.Choice != nil {
			prep.Choice.Fallback = prep.LevelFallback
		}
	}

	// Re-verify non-suspended tool and allowed repository before spawning.
	if err := s.checkHandoffToolNotSuspended(ctx, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: sess.OwnerUserID}
	if err := s.checkHandoffRepositoryApproved(ctx, opActor, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	return prep, nil
}

// launchWokenSuccessor creates the spawn action of a woken handoff and links it
// to the handoff, then posts the launch line in the thread.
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
	PopulateActionAccountParams(&params, targetAccountID, resolvedProv, ownerAccounts)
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

// GetDeliverySessionStates exposes the batch delivery-state read of the
// orchestration repository to the worker's warm-hibernation tick.
func (s *Service) GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetDeliverySessionStates(ctx, sessionIDs)
}

// GetOwnerCreditAndSuspensionStates evaluates switching suspensions and quota
// pauses for an owner's sessions from already-loaded session/installation data.
func (s *Service) GetOwnerCreditAndSuspensionStates(
	ctx context.Context,
	ownerUserID int64,
	sessions []orchestrationports.DeliverySessionCreditInput,
	installations []domain.Installation,
) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetOwnerCreditAndSuspensionStates(ctx, ownerUserID, sessions, installations)
}
