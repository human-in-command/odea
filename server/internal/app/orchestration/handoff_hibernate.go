package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// Warm hibernation: the wake-up of a hibernated handoff, and the rules that
// decide which messages wake a sleeping session.

// inheritedSetup returns what a session runs on: its model, effort and level,
// with the depth of its launch chain and the parameters of its last launch.
func (s *Service) inheritedSetup(ctx context.Context, sess domain.SessionDetail) (model, reasoning, level string, depth int, prevSpawnParams map[string]any) {
	var launchParams []byte
	depth = 1
	if m, rsn, _, mErr := s.stores.HandoffInventory.GetSessionHandoffMetadata(ctx, sess.ID); mErr == nil {
		model = m
		reasoning = rsn
	}
	if prevSpawn, err := s.stores.HandoffInventory.GetSessionLastSpawnAction(ctx, sess.ID); err == nil && prevSpawn != nil {
		if prevSpawn.Depth > 0 {
			depth = prevSpawn.Depth
		}
		if len(prevSpawn.Parameters) > 0 {
			_ = json.Unmarshal(prevSpawn.Parameters, &prevSpawnParams)
			launchParams = prevSpawn.Parameters
		}
	}
	if model == "" && prevSpawnParams != nil {
		if m, ok := prevSpawnParams["model"].(string); ok {
			model = strings.TrimSpace(m)
		}
	}
	if reasoning == "" && prevSpawnParams != nil {
		if r, ok := prevSpawnParams["reasoning"].(string); ok {
			reasoning = strings.TrimSpace(r)
		}
	}
	// The level of the launch holds while the session runs the model of that launch.
	level = domain.LaunchLevelKept(domain.InferSessionTool(sess.Adapter, sess.AgentType), model, reasoning, launchParams)
	return model, reasoning, level, depth, prevSpawnParams
}

// keptSetupHandoff is the setup a warm hibernation keeps for its wake-up: the
// tool, model, effort and level the session runs on (deducing the level from
// the running model when the launch had none). It arbitrates nothing and refuses
// nothing: a sleep costs nothing, and the wake-up arbitrates at that level.
func (s *Service) keptSetupHandoff(ctx context.Context, sess domain.SessionDetail) preparedHandoff {
	tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	model, reasoning, level, depth, prevSpawnParams := s.inheritedSetup(ctx, sess)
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
		Tool:          tool,
		Model:         model,
		Reasoning:     reasoning,
		Level:         level,
		Isolation:     domain.IsolationForSuccessor(prevSpawnParams, tool, false),
		CurrentTool:   tool,
		CurrentModel:  model,
		CurrentEffort: reasoning,
		Depth:         depth,
	}
}

// WakeHibernatedHandoffsForThread atomically wakes all hibernated handoffs
// linked to an open, non-archived thread and spawns their fresh successors
// after re-verifying ZDR, repository approval, and tool suspension policies.
// When excludeSessionID is non-nil, handoffs owned by that session are skipped
// so a session posting while shutting down cannot wake its own hibernated handoff.
func (s *Service) WakeHibernatedHandoffsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) (int, error) {
	if threadID <= 0 {
		return 0, nil
	}
	ids, err := s.stores.WarmHibernate.ListHibernatedHandoffIDsForThread(ctx, threadID, excludeSessionID)
	if err != nil {
		return 0, err
	}
	return s.wakeHibernatedHandoffIDs(ctx, threadID, ids)
}

// WakeHibernatedHandoffsForMessage wakes the hibernated handoffs of a thread
// after a message. A human message wakes all of them. An agent message wakes
// only the sessions it addresses or answers (domain.MessageWakesHibernatedSession).
func (s *Service) WakeHibernatedHandoffsForMessage(
	ctx context.Context,
	threadID int64,
	excludeSessionID *int64,
	msg domain.Message,
	replyParentSession *int64,
	humanAuthor bool,
) (int, []domain.SleepingSession, error) {
	if threadID <= 0 {
		return 0, nil, nil
	}
	ids, err := s.stores.WarmHibernate.ListHibernatedHandoffIDsForThread(ctx, threadID, excludeSessionID)
	if err != nil {
		return 0, nil, err
	}
	if humanAuthor {
		woken, wakeErr := s.wakeHibernatedHandoffIDs(ctx, threadID, ids)
		return woken, nil, wakeErr
	}
	var addressed []int64
	var asleep []domain.SleepingSession
	for _, id := range ids {
		h, hErr := s.stores.HandoffCore.GetHandoffByID(ctx, id)
		if hErr != nil {
			return 0, nil, hErr
		}
		sess, sErr := s.sessions.GetSessionByID(ctx, h.SessionID)
		if sErr != nil {
			return 0, nil, sErr
		}
		who := domain.SleepingSession{
			SessionID:   h.SessionID,
			AgentID:     h.AgentID,
			AgentName:   sess.AgentName,
			MachineName: sess.MachineName,
			Code:        sess.Code,
		}
		if domain.MessageWakesHibernatedSession(false, msg, who, replyParentSession) {
			addressed = append(addressed, id)
		} else {
			asleep = append(asleep, who)
		}
	}
	woken, wakeErr := s.wakeHibernatedHandoffIDs(ctx, threadID, addressed)
	return woken, asleep, wakeErr
}

// wakeHibernatedHandoffIDs wakes each handoff in turn. A refused wake keeps its
// handoff hibernated and is logged; the first refusal is returned.
func (s *Service) wakeHibernatedHandoffIDs(ctx context.Context, threadID int64, ids []int64) (int, error) {
	woken := 0
	var firstErr error
	for _, id := range ids {
		ok, wakeErr := s.wakeHibernatedHandoff(ctx, id, threadID)
		if wakeErr != nil {
			logger := s.logger
			if logger == nil {
				logger = slog.Default()
			}
			logger.Warn("warm hibernation wake refused or failed",
				slog.Int64("handoff_id", id),
				slog.Int64("thread_id", threadID),
				slog.String("error", wakeErr.Error()),
			)
			if firstErr == nil {
				firstErr = wakeErr
			}
			continue
		}
		if ok {
			woken++
		}
	}
	return woken, firstErr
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
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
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

		var handoffParams map[string]any
		if len(claimed.Parameters) > 0 {
			_ = json.Unmarshal(claimed.Parameters, &handoffParams)
		}
		prep, setupErr := s.wakeSetup(txCtx, sess, claimed, handoffParams)
		if setupErr != nil {
			return setupErr
		}
		action, handoff, lines, launchErr := s.launchWokenSuccessor(txCtx, sess, claimed, prep, handoffParams, wakeThreadID, now)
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
		inheritedModel, inheritedReasoning, inheritedLevel, _, _ := s.inheritedSetup(ctx, sess)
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
	handoffParams map[string]any,
) (preparedHandoff, error) {
	storedTool, _ := handoffParams["tool"].(string)
	storedModel, _ := handoffParams["model"].(string)
	storedReasoning, _ := handoffParams["reasoning"].(string)
	storedLevel, _ := handoffParams["level"].(string)
	storedFallback, _ := handoffParams["fallback_credit"].(bool)

	wakeLevel, err := s.wakeLevelForHandoff(ctx, sess, storedTool, storedModel, storedReasoning, storedLevel)
	if err != nil {
		return preparedHandoff{}, err
	}
	prep, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Level:       wakeLevel,
		Reason:      claimed.Reason,
		TriggerKind: claimed.TriggerKind,
		UnknownRank: domain.StandardRank,
	})
	if err != nil {
		return preparedHandoff{}, err
	}
	if sess.OwnerUserID > 0 {
		if !prep.Arbitrated {
			return preparedHandoff{}, fmt.Errorf("no model available for session %d at level %s", sess.ID, wakeLevel)
		}
		if prep.ArbitratedSaturated {
			if prep.ArbitratedSaturatedReason != "" {
				return preparedHandoff{}, fmt.Errorf("nothing available for session %d at level %s: %s", sess.ID, wakeLevel, prep.ArbitratedSaturatedReason)
			}
			return preparedHandoff{}, fmt.Errorf("all subscriptions for session %d at level %s are out of credit", sess.ID, wakeLevel)
		}
	}
	if storedFallback {
		prep.FallbackCredit = true
	}
	if prep.Arbitrated {
		prep.LaunchChoice = domain.ChoiceOdea
	} else {
		prep.LaunchChoice = domain.ChoiceOfMap(handoffParams)
	}
	if prep.LevelFallback == nil {
		prep.LevelFallback = shared.LevelFallbackOf(handoffParams)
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
	claimed domain.Handoff,
	prep preparedHandoff,
	handoffParams map[string]any,
	wakeThreadID int64,
	now time.Time,
) (domain.Action, domain.Handoff, []domain.HandoffTransferredThread, error) {
	if iso, ok := handoffParams["isolation"].(string); ok && strings.TrimSpace(iso) != "" && prep.Isolation == "" {
		if !prep.ToolChanged || domain.ToolSupportsIsolation(prep.Tool) {
			prep.Isolation = strings.TrimSpace(iso)
		}
	}
	handoffName := strings.TrimSpace(sess.Role)
	if handoffName == "" {
		handoffName = strings.TrimSpace(sess.AgentName)
	}
	if handoffName == "" {
		handoffName = prep.Tool
	}
	requesterLabel := strings.TrimSpace(claimed.RequesterHandle)
	if requesterLabel == "" {
		requesterLabel = sess.Handle()
	}
	note := strings.TrimSpace(claimed.HandoffNote)
	instruction := s.buildSuccessorInstruction(ctx, sess, requesterLabel, note, prep.Choice, prep.FallbackCredit, now, true)

	originalRole, originalBrief := s.resolveHandoffOriginalContext(ctx, sess)
	paramsMap := map[string]any{
		"machine_id":             sess.MachineID,
		"machine":                sess.MachineName,
		"predecessor_id":         sess.ID,
		"predecessor_session_id": sess.ID,
		"handoff_id":             claimed.ID,
		"tool":                   prep.Tool,
		"repo":                   sess.Repo,
		"repository":             sess.Repo,
		"cwd":                    sess.CWD,
		"folder":                 sess.CWD,
		"role":                   sess.Role,
		"name":                   handoffName,
		"brief":                  note,
		"instruction":            instruction,
		"handoff_note_len":       len(note),
	}
	addOriginalHandoffContext(paramsMap, originalRole, originalBrief)
	applyHandoffOptionalParams(paramsMap, prep, parsePositiveInt64Value(handoffParams["approved_by"]))
	var originThreadID *int64
	if wakeThreadID > 0 {
		tid := wakeThreadID
		paramsMap["thread_id"] = tid
		originThreadID = &tid
	} else if rawTID, ok := handoffParams["thread_id"]; ok {
		if tid := parsePositiveInt64Value(rawTID); tid > 0 {
			paramsMap["thread_id"] = tid
			originThreadID = &tid
		}
	}
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(ctx, sess, prep)
	if err != nil {
		return domain.Action{}, domain.Handoff{}, nil, err
	}
	PopulateActionAccountParams(paramsMap, targetAccountID, resolvedProv, ownerAccounts)
	paramsJSON, _ := json.Marshal(paramsMap)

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
	instProvByMachineTool map[int64]map[string]string,
) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetOwnerCreditAndSuspensionStates(ctx, ownerUserID, sessions, instProvByMachineTool)
}
