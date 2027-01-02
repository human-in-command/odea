package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// It returns the approval to record, 0 when none applies.
func (s *Service) checkHandoffMaxLevel(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, prep preparedHandoff, in RequestHandoffInput) (int64, error) {
	if !domain.RequiresMaxLevelApproval(actor, domain.MaxRank) {
		return 0, nil
	}
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return 0, err
	}
	sameTool := strings.EqualFold(domain.NormalizeToolAlias(prep.Tool), domain.NormalizeToolAlias(prep.CurrentTool))
	if sameTool && prep.Model != "" && domain.CanonicalModelID(prep.Model) == domain.CanonicalModelID(prep.CurrentModel) {
		// Same model: a rise only when its effort is ranked max by the owner.
		if !domain.EffortRisesToMax(prep.Tool, prep.Model, prep.CurrentEffort, prep.Reasoning, choices, legacy) {
			return 0, nil
		}
	}
	if domain.RunsAtMax(prep.CurrentTool, prep.CurrentModel, prep.CurrentEffort, choices, legacy) {
		return 0, nil
	}
	var levelRank int
	if strings.TrimSpace(in.Level) != "" {
		levelRank, _ = domain.ParseLevel(in.Level)
	}
	var inst *domain.Installation
	if prep.Model == "" {
		found, err := s.stores.Installations.FindInstallationByMachineAndTool(ctx, sess.MachineID, prep.Tool)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return 0, fmt.Errorf("find installation on machine %d: %w", sess.MachineID, err)
		}
		if err == nil {
			inst = &found
		}
	}
	modelRank, unknownModel := toolaccountsapp.GuardedModelRank(prep.Tool, prep.Model, prep.Reasoning, inst, levelRank, choices, legacy)
	return s.launches.CheckMaxLevelApproval(ctx, actor, in.ApprovedBy, unknownModel, levelRank, modelRank)
}

func (s *Service) RequestHandoff(ctx context.Context, actor domain.Actor, sessionID int64, in RequestHandoffInput) (domain.Handoff, error) {
	sess, trigger, err := s.loadHandoffRequestSession(ctx, actor, sessionID, in)
	if err != nil {
		return domain.Handoff{}, err
	}
	prep, approvedBy, err := s.prepareRequestedHandoff(ctx, actor, sess, in)
	if err != nil {
		return domain.Handoff{}, err
	}
	delayMin := in.DelayMinutes
	if delayMin <= 0 {
		delayMin = domain.HandoffDefaultDelayMinutes
	}
	now := s.clock.Now().UTC()
	var emergencyCause domain.UnavailableCause
	if trigger == domain.HandoffTriggerManual && strings.TrimSpace(in.HandoffNote) == "" && !in.KeepContinuation && !prep.WaitsForLevels {
		emergencyCause, err = s.manualHandoffNoNoteCause(ctx, sess.ID, now)
		if err != nil {
			return domain.Handoff{}, err
		}
		if emergencyCause != "" {
			prep.FallbackCredit = true
		}
	}
	dueAt := now.Add(time.Duration(delayMin) * time.Minute)
	paramsJSON, err := s.buildRequestHandoffParams(ctx, sess, prep, in, approvedBy)
	if err != nil {
		return domain.Handoff{}, err
	}
	reqAgentID, reqSessionID, handle := requestHandoffRequester(actor, sess)
	ownerID := sess.OwnerUserID
	creation := requestHandoffCreation{
		sess: sess, prep: prep, in: in, trigger: trigger,
		emergencyCause: emergencyCause,
		paramsJSON:     paramsJSON, dueAt: dueAt, now: now,
		approvedBy: approvedBy, handle: handle,
		reqAgentID: reqAgentID, reqSessionID: reqSessionID,
		delayMin: delayMin, ownerID: ownerID,
	}
	created, launchAction, stageLines, notifiedNote, err := s.createRequestedHandoff(ctx, actor, creation)
	if err != nil {
		shared.RecordConductGuardrailBlock(ctx, s.conductRepo, s.logger, actor, 0, &ownerID, "request_handoff", now, err)
		return domain.Handoff{}, err
	}
	s.publishRequestedHandoffResult(ctx, sess, created, launchAction, stageLines, notifiedNote, now)
	if strings.TrimSpace(in.HandoffNote) != "" {
		shared.RecordHandoffNoteConduct(ctx, s.conductRepo, s.logger, in.HandoffNote, sess.AgentID, sess.ID, &ownerID, now)
	}
	return created, nil
}

func (s *Service) loadHandoffRequestSession(ctx context.Context, actor domain.Actor, sessionID int64, in RequestHandoffInput) (_ domain.SessionDetail, _ string, err error) {
	defer func() { err = domain.ReadFailed(err) }()
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return domain.SessionDetail{}, "", domain.Forbidden(
			apiv3.CodeAccessDenied,
			"External gateways cannot initiate session handoffs.",
			"Authenticate as a session, machine, or operator.",
		)
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, "", domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return domain.SessionDetail{}, "", err
	}
	if !domain.CanPerformSessionAction(domain.SessionActionHandoff, domain.SessionActionRelation{
		Owner: sess.OwnerUserID == actor.UserID,
	}) {
		return domain.SessionDetail{}, "", domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot initiate a handoff for a session belonging to another owner.",
			"Target a session within your own workspace.",
		)
	}
	if ref := domain.CheckHandoffScope(actor, sess.MachineID); ref != nil {
		return domain.SessionDetail{}, "", ref
	}
	if sess.EndedAt != nil {
		return domain.SessionDetail{}, "", domain.Conflict(
			apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", sessionID),
			"Start a new session instead of requesting a handoff.",
		)
	}
	if s.stores.Handoffs != nil {
		existingState, bErr := s.stores.Handoffs.GetBlockingHandoffStateBySession(ctx, sessionID)
		if bErr != nil {
			return domain.SessionDetail{}, "", bErr
		}
		if ref := domain.CheckSessionHandoffCreation(sessionID, existingState); ref != nil {
			return domain.SessionDetail{}, "", ref
		}
	}
	ref := sess.Code
	if ref == "" {
		ref = fmt.Sprint(sess.ID)
	}
	if err := domain.CheckHandoffReason(actor, ref, in.Tool, in.Model, in.Reasoning, in.Level, in.ApprovedBy, in.Reason); err != nil {
		return domain.SessionDetail{}, "", err
	}
	trigger := strings.TrimSpace(in.TriggerKind)
	if trigger != domain.HandoffTriggerAuto && trigger != domain.HandoffTriggerHibernate {
		trigger = domain.HandoffTriggerManual
	}
	// 30-minute AFTER_RETURN anti-loop guard for automatic handoffs.
	if trigger == domain.HandoffTriggerAuto {
		dec, cErr := s.handoffReturnCooldown(ctx, sess.ID, in.TriggerContext, in.TriggerThreshold)
		if cErr != nil {
			return domain.SessionDetail{}, "", fmt.Errorf("read the last return of session %d: %w", sess.ID, cErr)
		}
		if dec.Active {
			return domain.SessionDetail{}, "", domain.Conflict(
				apiv3.CodeHandoffInProgress,
				fmt.Sprintf("Session %d recently completed a handoff takeover; waiting for the 30-minute post-return cooldown.", sess.ID),
				"Wait until 30 minutes after the successor's return before triggering another automatic handoff.",
			)
		}
	}
	// Checked on the caller's input only: the delayed launch replays the
	// resolved tool with the stored level through prepareHandoffLaunch.
	if ref := domain.CheckLevelWithoutExplicitChoice(in.Level, in.Tool, in.Model); ref != nil {
		return domain.SessionDetail{}, "", ref
	}
	return sess, trigger, nil
}

func (s *Service) prepareRequestedHandoff(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, in RequestHandoffInput) (_ preparedHandoff, _ int64, err error) {
	defer func() { err = domain.ReadFailed(err) }()
	var prep preparedHandoff
	if in.KeepContinuation {
		// A warm hibernation keeps the setup as it is and is never refused for
		// credit or tool: the wake-up checks the setup.
		if prep, err = s.keptSetupHandoff(ctx, sess); err != nil {
			return preparedHandoff{}, 0, err
		}
	} else {
		var prepErr error
		in.ActorKind = actor.Kind
		in.OwnerChose = actor.Kind == domain.ActorOperator && (requesterNamedSetup(in) || handoffNamesExplicitChoice(in))
		launchChoice := domain.HandoffLaunchChoice(handoffNamesExplicitChoice(in))
		allowFallback := domain.HandoffAllowsToolFallback(in.TriggerKind, launchChoice, handoffNamesExplicitChoice(in), in.ToolAccountID)
		prep, _, prepErr = prepareWithToolFallback(in.TriedTools, domain.InferSessionTool(sess.Adapter, sess.AgentType), allowFallback, func(tried []string) (preparedHandoff, error) {
			attempt := in
			attempt.TriedTools = tried
			if len(tried) > 0 {
				attempt.Tool, attempt.Model, attempt.ToolAccountID = "", "", 0
			}
			cand, err := s.prepareHandoffLaunch(ctx, sess, attempt)
			if err != nil {
				return cand, err
			}
			if err := s.checkHandoffRepositoryApproved(ctx, actor, sess, cand.Tool); err != nil {
				return cand, err
			}
			return cand, nil
		})
		prep.LaunchChoice = launchChoice
		if errors.Is(prepErr, domain.ErrOutsideLevels) {
			prep.WaitsForLevels, prep.WaitCause, prepErr = true, domain.HandoffWaitCauseOf(prepErr), nil
		}
		if prepErr != nil {
			ownerID := sess.OwnerUserID
			shared.RecordConductGuardrailBlock(ctx, s.conductRepo, s.logger, actor, 0, &ownerID, "request_handoff", s.clock.Now().UTC(), prepErr)
			return preparedHandoff{}, 0, prepErr
		}
	}
	// Max-tier guardrail on a level rise: the successor's final model (or
	// the target tool's declared default), ranked with the owner's settings.
	// Keeping the same model, or a session already at max, is no rise.
	approvedBy, err := s.checkHandoffMaxLevel(ctx, actor, sess, prep.judgedForMax(in), in)
	if err != nil {
		return preparedHandoff{}, 0, err
	}
	return prep, approvedBy, nil
}

func (s *Service) buildRequestHandoffParams(ctx context.Context, sess domain.SessionDetail, prep preparedHandoff, in RequestHandoffInput, approvedBy int64) ([]byte, error) {
	originalRole, originalBrief := s.resolveHandoffOriginalContext(ctx, sess)
	params := handoffParameters{
		Confirm:           in.Confirm,
		Depth:             prep.Depth,
		FallbackCredit:    prep.FallbackCredit,
		Isolation:         prep.Isolation,
		Level:             prep.Level,
		LevelFallback:     prep.LevelFallback,
		Model:             prep.Model,
		OriginalBrief:     strings.TrimSpace(originalBrief),
		OriginalRole:      strings.TrimSpace(originalRole),
		PromptCacheTTL:    storedHandoffPromptCacheTTL(in.PromptCacheTTL, prep.PromptCacheTTL),
		PromptCacheOrigin: prep.PromptCacheOrigin,
		Provider:          prep.Provider,
		Reasoning:         prep.Reasoning,
		RequesterNamed:    requesterNamedSetup(in),
		Tool:              prep.Tool,
		ToolChanged:       prep.ToolChanged,
		ToolNamed:         handoffNamesExplicitChoice(in),
		TriedTools:        prep.TriedTools,
		AskedReasoning:    strings.TrimSpace(in.Reasoning),
	}
	if prep.LaunchChoice == domain.ChoiceOdea {
		// who chose the setup, kept for the deposit that replays it
		params.Choice = domain.ChoiceOdea
	}
	if approvedBy > 0 {
		params.ApprovedBy = approvedBy
	}
	if prep.TargetAccountID != nil && *prep.TargetAccountID > 0 {
		params.ToolAccountID = *prep.TargetAccountID
	}
	if prep.WaitsForLevels {
		params.keepAskedOnly(in, approvedBy)
	}
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal handoff parameters: %w", err)
	}
	return paramsJSON, nil
}

func requestHandoffRequester(actor domain.Actor, sess domain.SessionDetail) (*int64, *int64, string) {
	var reqAgentID, reqSessionID *int64
	if actor.AgentID > 0 {
		aid := actor.AgentID
		reqAgentID = &aid
	}
	if actor.SessionID > 0 {
		sid := actor.SessionID
		reqSessionID = &sid
	}
	handle := actor.Handle()
	if handle == "" {
		handle = sess.Handle()
	}
	return reqAgentID, reqSessionID, handle
}

type requestHandoffCreation struct {
	sess           domain.SessionDetail
	prep           preparedHandoff
	in             RequestHandoffInput
	trigger        string
	emergencyCause domain.UnavailableCause
	paramsJSON     []byte
	dueAt          time.Time
	now            time.Time
	approvedBy     int64
	handle         string
	reqAgentID     *int64
	reqSessionID   *int64
	delayMin       int
	ownerID        int64
	loaded         shared.HandoffContext
	aidLines       []string
}

func (s *Service) manualHandoffNoNoteCause(ctx context.Context, sessionID int64, now time.Time) (domain.UnavailableCause, error) {
	var (
		state domain.DeliverySessionState
		err   error
	)
	if s.stores.Delivery != nil {
		state, err = s.stores.Delivery.GetDeliverySessionState(ctx, sessionID)
	} else if s.stores.DeliveryState != nil {
		var states map[int64]domain.DeliverySessionState
		states, err = s.stores.DeliveryState.GetDeliverySessionStates(ctx, []int64{sessionID})
		if err == nil {
			var ok bool
			state, ok = states[sessionID]
			if !ok {
				err = domain.ErrNotFound
			}
		}
	} else {
		return "", nil
	}
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", domain.ReadFailed(fmt.Errorf("read delivery state for session %d: %w", sessionID, err))
	}
	return state.ManualHandoffNoNoteCause(now), nil
}

func (s *Service) createRequestedHandoff(ctx context.Context, actor domain.Actor, c requestHandoffCreation) (domain.Handoff, *domain.Action, []domain.HandoffTransferredThread, bool, error) {
	var created domain.Handoff
	var launchAction *domain.Action
	var notifiedNote bool
	var stageLines []domain.HandoffTransferredThread
	// Before the transaction: a failed secondary read would abort it.
	if strings.TrimSpace(c.in.HandoffNote) != "" || c.emergencyCause != "" {
		c.loaded = s.loadHandoffContext(ctx, c.sess, c.now)
	} else {
		c.aidLines = s.handoffMemoryAidLines(ctx, c.sess, c.now)
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.observeRequestedSetup(txCtx, actor, c); err != nil {
			return err
		}
		var waitingSince *time.Time
		if c.prep.WaitsForLevels && c.prep.WaitCause.Valid() {
			ws := c.now
			waitingSince = &ws
		}
		h, txErr := s.stores.HandoffCore.CreateHandoff(txCtx, domain.Handoff{
			SessionID:          c.sess.ID,
			AgentID:            c.sess.AgentID,
			State:              domain.HandoffStateNote,
			RequesterKind:      launchapp.RequesterKindOf(actor),
			RequesterAgentID:   c.reqAgentID,
			RequesterSessionID: c.reqSessionID,
			RequesterHandle:    c.handle,
			OwnerUserID:        &c.ownerID,
			Parameters:         c.paramsJSON,
			Reason:             strings.TrimSpace(c.in.Reason),
			RequestedAt:        c.now,
			DueAt:              &c.dueAt,
			TriggerKind:        c.trigger,
			TriggerContext:     c.in.TriggerContext,
			TriggerThreshold:   c.in.TriggerThreshold,
			WaitCause:          c.prep.WaitCause,
			WaitingSince:       waitingSince,
		})
		if txErr != nil {
			var ref *domain.Refusal
			if errors.As(txErr, &ref) {
				return txErr
			}
			if errors.Is(txErr, domain.ErrConflict) {
				return domain.Conflict(
					apiv3.CodeHandoffInProgress,
					fmt.Sprintf("Session %d already has an active handoff in progress.", c.sess.ID),
					"Wait for the current handoff to complete or deposit its handoff note.",
				)
			}
			return txErr
		}
		created = h
		if s.stores.AutoHandoffNotices != nil {
			if cErr := s.stores.AutoHandoffNotices.ClearAutoHandoffNotice(txCtx, c.sess.ID); cErr != nil {
				return cErr
			}
		}
		hid := h.ID
		if txErr = s.launches.ConsumeMaxLevelApproval(txCtx, actor, c.approvedBy, "handoff", nil, &hid); txErr != nil {
			return txErr
		}
		if note := strings.TrimSpace(c.in.HandoffNote); note != "" && c.prep.WaitsForLevels {
			kept, lines, err := s.keepWaitingNoteTx(txCtx, c.sess, h.ID, note, c.prep.WaitCause, c.now)
			created, stageLines = kept, lines
			created.WaitsForLevels = true
			return err
		} else if note != "" {
			instruction := buildSuccessorInstruction(c.loaded, c.sess, c.handle, note, c.prep.Choice, c.prep.FallbackCredit, false)
			updated, act, lines, err := s.launchRequestedHandoffNote(txCtx, actor, c, h, note, instruction)
			if err != nil {
				return err
			}
			created = updated
			launchAction = act
			stageLines = lines
			return nil
		}
		if c.emergencyCause != "" {
			note := domain.EmergencyHandoffNote(c.emergencyCause)
			instruction := buildEmergencySuccessorInstruction(c.loaded, c.sess, c.handle, c.prep.Choice, c.emergencyCause, false)
			updated, act, lines, err := s.launchRequestedHandoffNote(txCtx, actor, c, h, note, instruction)
			if err != nil {
				return err
			}
			created = updated
			launchAction = act
			stageLines = lines
			return nil
		}
		signalBCID, err := s.notifyRequestedHandoffNote(txCtx, c, h.ID)
		if err != nil {
			return err
		}
		if signalBCID > 0 {
			created.NoteSignalBCID = &signalBCID
		}
		notifiedNote = true
		return nil
	})
	if err != nil {
		return domain.Handoff{}, nil, nil, false, err
	}
	return created, launchAction, stageLines, notifiedNote, nil
}

func (s *Service) launchRequestedHandoffNote(txCtx context.Context, actor domain.Actor, c requestHandoffCreation, h domain.Handoff, note, instruction string) (domain.Handoff, *domain.Action, []domain.HandoffTransferredThread, error) {
	originalRole, originalBrief := c.loaded.OriginalRole, c.loaded.OriginalBrief
	launch := newSuccessorLaunchParams(c.sess, successorLaunch{
		handoffID: h.ID, prep: c.prep, brief: note, instruction: instruction,
		originalRole: originalRole, originalBrief: originalBrief,
	})
	launch.Model = &c.prep.Model
	applyHandoffOptionalParams(&launch, c.prep, c.approvedBy)
	targetInstID, targetAccountID, resolvedProv, ownerAccounts, err := s.handoffSpawnActionTarget(txCtx, c.sess, c.prep)
	if err != nil {
		return domain.Handoff{}, nil, nil, err
	}
	toolaccountsapp.PopulateActionAccountParams(&launch, targetAccountID, resolvedProv, ownerAccounts)
	actParams, _ := json.Marshal(launch)
	act, actErr := s.stores.Launches.CreateAction(txCtx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetSessionID:      nil,
		TargetInstallationID: targetInstID,
		TargetToolAccountID:  targetAccountID,
		RequesterKind:        launchapp.RequesterKindOf(actor),
		RequesterAgentID:     c.reqAgentID,
		RequesterSessionID:   c.reqSessionID,
		RequesterHandle:      c.handle,
		Depth:                c.prep.Depth,
		State:                domain.ActionStateRequested,
		Parameters:           actParams,
		RequestedAt:          c.now,
	})
	if actErr != nil {
		return domain.Handoff{}, nil, nil, actErr
	}
	updated, upErr := s.stores.HandoffRelay.UpdateHandoffNoteAndLaunch(txCtx, h.ID, note, act.ID, c.now)
	if upErr != nil {
		return domain.Handoff{}, nil, nil, upErr
	}
	lines, lErr := s.postHandoffDepositAndLaunchLinesTx(txCtx, updated, c.sess, act.ID, c.now)
	if lErr != nil {
		return domain.Handoff{}, nil, nil, lErr
	}
	return updated, &act, lines, nil
}

// The first breadcrumb is the initial handoff signal: its id is recorded on the handoff, in the
// same transaction, so the delivery ack can stamp the reminder baseline (#858).
func (s *Service) notifyRequestedHandoffNote(txCtx context.Context, c requestHandoffCreation, handoffID int64) (int64, error) {
	sid := c.sess.ID
	var reqLine string
	if c.trigger == domain.HandoffTriggerHibernate {
		reqLine = domain.HandoffHibernateLineRequest(c.sess.Code, c.sess.Role, float64(c.delayMin))
	} else if c.trigger == domain.HandoffTriggerAuto && c.in.TriggerContext != nil && c.in.TriggerThreshold != nil {
		reqLine = domain.HandoffAutoLineRequest(c.sess.Code, c.sess.Role, *c.in.TriggerContext, *c.in.TriggerThreshold, float64(c.delayMin))
	} else {
		reqLine = domain.HandoffLineRequest(c.sess.Code, c.sess.Role, c.handle, float64(c.delayMin))
	}
	signalBCID, bErr := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, c.sess.AgentID, &sid, domain.BreadcrumbKindSignal, reqLine, c.now)
	if bErr != nil {
		return 0, bErr
	}
	if s.stores.HandoffReminders != nil {
		if rErr := s.stores.HandoffReminders.RecordHandoffNoteSignal(txCtx, handoffID, signalBCID); rErr != nil {
			return 0, rErr
		}
	}
	// Emit open-thread memory aid breadcrumbs so the outgoing session does not
	// have to recall its threads from memory.
	for _, aidLine := range c.aidLines {
		if _, bErr := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, c.sess.AgentID, &sid, domain.BreadcrumbKindSignal, aidLine, c.now); bErr != nil {
			return 0, bErr
		}
	}
	return signalBCID, nil
}

// handoffMemoryAidLines reads the threads the outgoing session is reminded of.
// The handoff never fails for them. Call it outside any transaction.
func (s *Service) handoffMemoryAidLines(ctx context.Context, sess domain.SessionDetail, now time.Time) []string {
	inv, err := s.stores.HandoffInventory.BuildSessionThreadInventory(ctx, sess.ID, sess.AgentID, now)
	if err != nil {
		logger := s.logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.WarnContext(ctx, "threads of a handoff could not be read",
			slog.Int64("session", sess.ID), slog.String("error", err.Error()))
		return []string{domain.HandoffLineThreadsUnread}
	}
	shared.DecryptHandoffInventoryAttachments(s.secretKeys, inv)
	return domain.HandoffMemoryAidLines(inv)
}

func (s *Service) publishRequestedHandoffResult(ctx context.Context, sess domain.SessionDetail, created domain.Handoff, launchAction *domain.Action, stageLines []domain.HandoffTransferredThread, notifiedNote bool, now time.Time) {
	shared.PublishUserEvent(ctx, s.bus, s.clock, sess.OwnerUserID, domain.LiveHandoffRequested{HandoffID: created.ID, SessionID: sess.ID})
	if launchAction != nil {
		s.publishHandoffStageLines(ctx, created.ID, stageLines, now)
		shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
			ActionID:  launchAction.ID,
			HandoffID: created.ID,
			Type:      launchAction.Type,
		})
	} else if notifiedNote && s.bus != nil && sess.MachineID > 0 {
		// The payload holds integers only: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LiveHandoffRequested{HandoffID: created.ID, SessionID: sess.ID}, "", now)
		_ = s.bus.Publish(ctx, shared.MachineDeliveryChannel(sess.MachineID), ev)
	}
}

func (s *Service) checkHandoffRepositoryApproved(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, tool string) error {
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return err
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if err != nil {
		return err
	}
	if ref := launchapp.CheckRepositoryApproval(actor, sess.MachineID, sess.MachineName, tool, sess.Repo, sess.CWD, insts, choices); ref != nil {
		return ref
	}
	return nil
}
