package handoff

// Handoff note deposits: attachment completion and post-attach follow-up.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) CompleteHandoffInAttachTx(
	txCtx context.Context,
	act domain.Action,
	sess domain.SessionDetail,
	paramHandoffID int64,
	now time.Time,
) (bool, int64, []domain.HandoffTransferredThread, error) {
	handoff, hasHandoff, err := s.resolveAttachHandoff(txCtx, act, paramHandoffID)
	if err != nil || !hasHandoff {
		return false, 0, nil, err
	}
	oldSess, hasOldSess, predLabel, err := s.attachPredecessor(txCtx, handoff)
	if err != nil {
		return false, 0, nil, err
	}
	switch handoff.State {
	case domain.HandoffStateLaunch, domain.HandoffStateNote:
		handled, err := s.checkHandoffAttachmentGuard(txCtx, handoff, oldSess, hasOldSess, sess, predLabel, act.Parameters, now)
		if err != nil {
			return false, 0, nil, err
		}
		if handled {
			return false, 0, nil, nil
		}
		done, transferredThreads, err := s.completeAttachedHandoff(txCtx, handoff, oldSess, sess, predLabel, now)
		if err != nil {
			return false, 0, nil, err
		}
		if done {
			return true, handoff.ID, transferredThreads, nil
		}
	case domain.HandoffStateAbandoned:
		if err := s.noteLateSuccessorOnAbandoned(txCtx, handoff, sess, predLabel, now); err != nil {
			return false, 0, nil, err
		}
	}
	return false, 0, nil, nil
}

// checkHandoffAttachmentGuard guards against cross-agent / mismatched machine
// or repository attachments, abandoning the handoff on a mismatch.
func (s *Service) checkHandoffAttachmentGuard(txCtx context.Context, handoff domain.Handoff, oldSess domain.SessionDetail, hasOldSess bool, sess domain.SessionDetail, predLabel string, launchParams []byte, now time.Time) (bool, error) {
	if !hasOldSess {
		return false, nil
	}
	// The tool the successor was really launched with, not the stored request.
	expectedTool := domain.LaunchedToolChange(launchParams, domain.InferSessionTool(oldSess.Adapter, oldSess.AgentType))
	reason := domain.CheckHandoffAttachment(
		oldSess.AgentID, sess.AgentID,
		oldSess.MachineID, sess.MachineID,
		oldSess.Repo, sess.Repo,
		expectedTool,
	)
	if reason == "" {
		return false, nil
	}
	abandoned, abErr := s.stores.Handoffs.AbandonHandoff(txCtx, handoff.ID, domain.HandoffAbandonLaunchFailed, reason, now)
	if abErr != nil {
		return false, abErr
	}
	if abandoned && oldSess.EndedAt == nil {
		oid := oldSess.ID
		if _, bErr := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, oldSess.AgentID, &oid, domain.BreadcrumbKindSignal, domain.HandoffLineAbandoned(handoff.ID, reason), now); bErr != nil {
			return false, bErr
		}
	}
	if err := s.stores.HandoffRelay.SetAbandonedHandoffSuccessor(txCtx, handoff.ID, sess.ID); err != nil {
		return false, err
	}
	sid := sess.ID
	if _, bErr := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, sess.AgentID, &sid, domain.BreadcrumbKindSignal, domain.HandoffLineLateSuccessor(predLabel, hasOldSess && oldSess.EndedAt != nil), now); bErr != nil {
		return false, bErr
	}
	return true, nil
}

func (s *Service) completeAttachedHandoff(txCtx context.Context, handoff domain.Handoff, oldSess domain.SessionDetail, sess domain.SessionDetail, predLabel string, now time.Time) (bool, []domain.HandoffTransferredThread, error) {
	next := s.readSuccession(txCtx, handoff, sess.ID)
	if next.Code != "" {
		sess.Code = next.Code
	}
	succLabel := fmt.Sprintf("%s#%s", sess.Handle(), sess.Code)
	detail := s.handoffEventData(txCtx, handoff, oldSess)
	detail.SuccessorSessionID = sess.ID
	detail.Predecessor = predLabel
	detail.Successor = succLabel
	if oldSess.Code != "" && sess.Code == oldSess.Code {
		if next.PredecessorRank > 0 {
			detail.Relay = next.PredecessorRank + 1
		}
	}
	relayContent := domain.HandoffTakeoverContent(detail)
	_, relayEvData, encErr := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if encErr != nil {
		return false, nil, encErr
	}
	done, transferredThreads, txErr := s.stores.HandoffRelay.CompleteHandoffAttachment(
		txCtx, handoff.ID, handoff.SessionID, sess.AgentID, sess.ID, relayContent, relayEvData, now,
	)
	if txErr != nil {
		return false, nil, txErr
	}
	return done, transferredThreads, nil
}

func (s *Service) noteLateSuccessorOnAbandoned(txCtx context.Context, handoff domain.Handoff, sess domain.SessionDetail, predLabel string, now time.Time) error {
	if err := s.stores.HandoffRelay.SetAbandonedHandoffSuccessor(txCtx, handoff.ID, sess.ID); err != nil {
		return err
	}
	sid := sess.ID
	line := domain.HandoffLineLateSuccessor(predLabel, s.predecessorEnded(txCtx, handoff))
	if _, bErr := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, sess.AgentID, &sid, domain.BreadcrumbKindSignal, line, now); bErr != nil {
		return bErr
	}
	return nil
}

// AfterHandoffAttached runs post-commit follow-up once a successor attaches to a handoff:
// terminates an idle Odea-spawned predecessor immediately, defers a mid-turn predecessor
// for gentle end (capped at 5m), or marks an externally managed predecessor as handed off.
func (s *Service) AfterHandoffAttached(ctx context.Context, handoffID int64, succSess domain.SessionDetail, now time.Time) {
	if s.sessions == nil || handoffID <= 0 {
		return
	}
	handoff, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if err != nil || handoff.State != domain.HandoffStateDone {
		return
	}
	oldSess, err := s.sessions.GetSessionByID(ctx, handoff.SessionID)
	if err != nil {
		return
	}
	var fallbackCredit, creditSwitch bool
	if len(handoff.Parameters) > 0 {
		p := readHandoffParameters(handoff.Parameters)
		fallbackCredit = p.FallbackCredit
		creditSwitch = p.CreditSwitch
	}
	// Credit switches and no-note timeout rescues end the predecessor at once.
	gentle := !domain.HandoffRequiresImmediateEnd(handoff.HandoffNote, fallbackCredit, creditSwitch)
	if gentle && s.ephemeral == nil {
		// Without a live presence store we cannot confirm whether the predecessor
		// is mid-turn; leave wait_ends_at armed for FinishHandoffIfIdle / sweeper.
		_ = s.stores.Handoffs.SetHandoffPendingEnd(ctx, handoff.ID, now)
		return
	}
	end, err := s.readOldSessionEnd(ctx, oldSess)
	if err != nil {
		s.deferredLogger().Warn("handoff: predecessor end postponed, read failed",
			slog.Int64("handoff_id", handoff.ID), slog.String("error", err.Error()))
		_ = s.stores.Handoffs.SetHandoffPendingEnd(ctx, handoff.ID, now)
		return
	}
	s.finishOldSession(ctx, handoff, oldSess, end, succSess.DisplayLabel(), gentle, now)
}

// DepositHandoffNote deposits a handoff note for an active handoff (or an
// active pre-compaction in-turn notice, #2412) and launches the successor.
// Missing continuity headings never block or return 422.
func (s *Service) DepositHandoffNote(ctx context.Context, actor domain.Actor, sessionID int64, note string) (domain.Handoff, domain.Action, error) {
	sess, trimmed, err := s.validateHandoffDepositSession(ctx, actor, sessionID, note)
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	handoff, err := s.stores.HandoffCore.GetActiveHandoffBySession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			if s.stores.Handoffs != nil {
				existingState, bErr := s.stores.Handoffs.GetBlockingHandoffStateBySession(ctx, sessionID)
				if bErr != nil {
					return domain.Handoff{}, domain.Action{}, domain.ReadFailed(bErr)
				}
				if ref := domain.CheckSessionHandoffCreation(sessionID, existingState); ref != nil {
					return domain.Handoff{}, domain.Action{}, ref
				}
			}
			if sess.EndedAt == nil && s.stores.AutoHandoffNotices != nil {
				notice, nErr := s.stores.AutoHandoffNotices.GetAutoHandoffNotice(ctx, sessionID)
				if nErr == nil {
					return s.depositInTurnNoticeHandoffNote(ctx, actor, sess, notice, trimmed)
				}
				if !errors.Is(nErr, domain.ErrNotFound) {
					return domain.Handoff{}, domain.Action{}, domain.ReadFailed(nErr)
				}
			}
			return domain.Handoff{}, domain.Action{}, domain.NotFound(
				apiv3.CodeNoHandoff,
				fmt.Sprintf("No active handoff was found for session %d.", sessionID),
				"Request a handoff before depositing a handoff note.",
			)
		}
		return domain.Handoff{}, domain.Action{}, err
	}
	if handoff.State != domain.HandoffStateNote || handoff.DepositedAt != nil {
		if handoff.State == domain.HandoffStateDone {
			return domain.Handoff{}, domain.Action{}, domain.CheckSessionHandoffCreation(sessionID, domain.HandoffState(handoff.State))
		}
		return domain.Handoff{}, domain.Action{}, domain.Conflict(
			apiv3.CodeHandoffInProgress,
			fmt.Sprintf("Handoff %d is already in state %q.", handoff.ID, handoff.State),
			"A handoff note has already been deposited.",
		)
	}
	now := s.clock.Now().UTC()
	if handoff.TriggerKind == domain.HandoffTriggerHibernate {
		return s.depositHibernateHandoffNote(ctx, actor, sess, handoff, trimmed, now)
	}
	handoffParams := readHandoffParameters(handoff.Parameters)
	prep, err := s.prepareHandoffDepositLaunch(ctx, actor, sess, handoff, handoffParams)
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	launchParams, err := s.buildHandoffDepositParams(ctx, actor, sess, handoff, prep, handoffParams, trimmed, now)
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	updatedHandoff, launchAction, stageLines, err := s.launchHandoffDeposit(ctx, actor, sess, handoff, prep, trimmed, now, launchParams)
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	s.publishHandoffStageLines(ctx, updatedHandoff.ID, stageLines, now)
	shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
		ActionID:  launchAction.ID,
		HandoffID: updatedHandoff.ID,
		Type:      launchAction.Type,
	})
	ownerID := sess.OwnerUserID
	shared.RecordHandoffNoteConduct(ctx, s.conductRepo, s.logger, trimmed, sess.AgentID, sess.ID, &ownerID, now)
	return updatedHandoff, launchAction, nil
}

func (s *Service) validateHandoffDepositSession(ctx context.Context, actor domain.Actor, sessionID int64, note string) (domain.SessionDetail, string, error) {
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return domain.SessionDetail{}, "", domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Authentication is required to deposit a handoff note.",
			"Authenticate as the owning session or operator.",
		)
	}
	if actor.Kind == domain.ActorSession && actor.SessionID != sessionID {
		return domain.SessionDetail{}, "", domain.Forbidden(
			apiv3.CodeForeignSession,
			"A session may only deposit its own handoff note.",
			"Target your own session identifier.",
		)
	}
	trimmed := strings.TrimSpace(note)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > domain.HandoffNoteMaxBase {
		return domain.SessionDetail{}, "", domain.InvalidInput(apiv3.CodeEmptyHandoffNote,
			"Handoff note must be between 1 and 200000 characters.",
			"Provide a non-empty handoff note.",
			apiv3.FieldProblem{Name: "note", Problem: "must be non-empty and <= 200000 characters"},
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
			"Session belongs to another owner.",
			"Target a session within your own workspace.",
		)
	}
	if ref := domain.CheckSessionScope(actor, sess.MachineID); ref != nil {
		return domain.SessionDetail{}, "", ref
	}
	return sess, trimmed, nil
}

// depositHibernateHandoffNote deposits a warm-hibernation note and terminates
// the source session without launching a successor.
func (s *Service) depositHibernateHandoffNote(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, handoff domain.Handoff, trimmed string, now time.Time) (domain.Handoff, domain.Action, error) {
	var updatedHandoff domain.Handoff
	var stageLines []domain.HandoffTransferredThread
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		updatedHandoff, txErr = s.stores.WarmHibernate.UpdateHandoffNoteAndHibernate(txCtx, handoff.ID, trimmed, now)
		if txErr != nil {
			return txErr
		}
		stageLines, txErr = s.postHandoffNoteDepositedLinesTx(txCtx, updatedHandoff, sess, true, now)
		return txErr
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.Action{}, domain.Conflict(
				apiv3.CodeHandoffInProgress,
				fmt.Sprintf("Handoff %d is no longer waiting for a handoff note.", handoff.ID),
				"A handoff note has already been deposited.",
			)
		}
		return domain.Handoff{}, domain.Action{}, err
	}
	s.publishHandoffStageLines(ctx, updatedHandoff.ID, stageLines, now)
	ownerID := sess.OwnerUserID
	shared.RecordHandoffNoteConduct(ctx, s.conductRepo, s.logger, trimmed, sess.AgentID, sess.ID, &ownerID, now)
	termAct, termErr := s.launches.TerminateSessionWithReason(ctx, actor, sess.ID, "Warm hibernation: handoff note deposited.", apiv3.SessionEndHibernated)
	if termErr != nil {
		var domErr *domain.Refusal
		if !errors.As(termErr, &domErr) || domErr.Code != apiv3.CodeSessionEnded {
			logger := s.logger
			if logger == nil {
				logger = slog.Default()
			}
			logger.Warn("warm hibernation source session terminate failed",
				slog.Int64("handoff_id", updatedHandoff.ID),
				slog.Int64("session_id", sess.ID),
				slog.String("error", termErr.Error()),
			)
		}
	}
	return updatedHandoff, termAct, nil
}

// prepareHandoffDepositLaunch re-prepares the successor launch from the
// stored handoff parameters, falling back cleanly when they no longer pass.
func (s *Service) prepareHandoffDepositLaunch(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, handoff domain.Handoff, handoffParams handoffParameters) (preparedHandoff, error) {
	storedTool, storedModel := handoffParams.Tool, handoffParams.Model
	storedReasoning, storedLevel := handoffParams.Reasoning, handoffParams.Level
	storedFallback := handoffParams.FallbackCredit
	storedAccountID, err := s.storedHandoffAccount(ctx, sess, handoffParams)
	if err != nil {
		return preparedHandoff{}, err
	}
	prep, prepErr := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		ToolAccountID:  storedAccountID,
		Tool:           storedTool,
		Model:          storedModel,
		Reasoning:      storedReasoning,
		Level:          storedLevel,
		PromptCacheTTL: reprepareCacheRequest(handoffParams.PromptCacheTTL),
		Reason:         handoff.Reason,
		TriggerKind:    handoff.TriggerKind,
		SetupByOdea:    !handoffParams.RequesterNamed,
	})
	if errors.Is(prepErr, domain.ErrUnavailable) {
		return preparedHandoff{}, prepErr
	}
	if prepErr != nil {
		// Fall back cleanly if stored parameters fail re-validation.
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
		// The data marks hold whatever made the preparation fail.
		project, err := s.loadHandoffProject(ctx, sess)
		if err != nil {
			return preparedHandoff{}, err
		}
		if err := project.check(prep.Tool, prep.Model); err != nil {
			return preparedHandoff{}, err
		}
		prep.Project = project
	}
	if storedFallback {
		prep.FallbackCredit = true
	}
	prep.LaunchChoice = domain.ChoiceOf(handoffParams.Choice)
	if prep.TargetAccountID == nil && handoffParams.ToolAccountID > 0 {
		id := handoffParams.ToolAccountID
		prep.TargetAccountID = &id
	}
	// A setup the arbitration chose, whose subscription was set aside since the
	// request (suspended, paused after a usage limit), is arbitrated again at the
	// same level, as a launch would: one arbitration, not a second rule.
	rearbitrated, err := s.rearbitrateSetAsideChoice(ctx, sess, handoff, &prep, handoffParams, storedLevel)
	if err != nil {
		return preparedHandoff{}, err
	}
	if !rearbitrated {
		// The level was arbitrated at the request: what it said then still holds.
		prep.LevelFallback = handoffParams.levelFallback()
		if prep.Choice != nil {
			prep.Choice.Fallback = prep.LevelFallback
		}
	}
	// The account may have been suspended since the handoff was requested.
	if err := s.checkHandoffToolNotSuspended(ctx, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	// The project's approval may have changed since the handoff was requested.
	if err := s.checkHandoffRepositoryApproved(ctx, actor, sess, prep.Tool); err != nil {
		return preparedHandoff{}, err
	}
	if iso := strings.TrimSpace(handoffParams.Isolation); iso != "" && prep.Isolation == "" {
		if !prep.ToolChanged || domain.ToolSupportsIsolation(prep.Tool) {
			prep.Isolation = iso
		}
	}
	if err := s.settlePromptCache(ctx, sess, &prep, handoffParams); err != nil {
		return preparedHandoff{}, err
	}
	consent, err := s.handoffSetupRefusal(ctx, actor.Kind, sess, prep.Tool)
	if err != nil {
		return preparedHandoff{}, err
	}
	if consent != nil {
		return preparedHandoff{}, depositRefusal(consent, actor.Kind)
	}
	return prep, nil
}

type handoffDepositLaunchParams struct {
	paramsJSON      []byte
	originThreadID  *int64
	targetInstID    *int64
	targetAccountID *int64
	handle          string
	reqAgentID      *int64
	reqSessionID    *int64
}

func (s *Service) buildHandoffDepositParams(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, handoff domain.Handoff, prep preparedHandoff, handoffParams handoffParameters, trimmed string, now time.Time) (handoffDepositLaunchParams, error) {
	requesterLabel := strings.TrimSpace(handoff.RequesterHandle)
	if requesterLabel == "" {
		requesterLabel = actor.Handle()
	}
	if requesterLabel == "" {
		requesterLabel = sess.Handle()
	}
	loaded := s.loadHandoffContext(ctx, sess, now)
	instruction := buildSuccessorInstruction(loaded, sess, requesterLabel, trimmed, prep.Choice, prep.FallbackCredit, false)
	originalRole, originalBrief := loaded.OriginalRole, loaded.OriginalBrief
	noteLen := len(trimmed)
	params := newSuccessorLaunchParams(sess, successorLaunch{
		handoffID: handoff.ID, prep: prep, brief: trimmed, instruction: instruction,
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
		return handoffDepositLaunchParams{}, err
	}
	toolaccountsapp.PopulateActionAccountParams(&params, targetAccountID, resolvedProv, ownerAccounts)
	paramsJSON, _ := json.Marshal(params)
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
	return handoffDepositLaunchParams{
		paramsJSON:      paramsJSON,
		originThreadID:  originThreadID,
		targetInstID:    targetInstID,
		targetAccountID: targetAccountID,
		handle:          handle,
		reqAgentID:      reqAgentID,
		reqSessionID:    reqSessionID,
	}, nil
}

// launchHandoffDeposit creates the successor spawn action and marks the
// handoff note launched, in one transaction.
func (s *Service) launchHandoffDeposit(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, handoff domain.Handoff, prep preparedHandoff, trimmed string, now time.Time, launchParams handoffDepositLaunchParams) (domain.Handoff, domain.Action, []domain.HandoffTransferredThread, error) {
	var (
		updatedHandoff domain.Handoff
		launchAction   domain.Action
		stageLines     []domain.HandoffTransferredThread
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		launchAction, txErr = s.stores.Launches.CreateAction(txCtx, domain.Action{
			Type:                 domain.ActionTypeSessionSpawn,
			TargetSessionID:      nil,
			TargetInstallationID: launchParams.targetInstID,
			TargetToolAccountID:  launchParams.targetAccountID,
			RequesterKind:        launchapp.RequesterKindOf(actor),
			RequesterAgentID:     launchParams.reqAgentID,
			RequesterSessionID:   launchParams.reqSessionID,
			RequesterHandle:      launchParams.handle,
			OriginThreadID:       launchParams.originThreadID,
			Depth:                prep.Depth,
			State:                domain.ActionStateRequested,
			Parameters:           launchParams.paramsJSON,
			RequestedAt:          now,
		})
		if txErr != nil {
			return txErr
		}
		updatedHandoff, txErr = s.stores.HandoffRelay.UpdateHandoffNoteAndLaunch(txCtx, handoff.ID, trimmed, launchAction.ID, now)
		if txErr != nil {
			return txErr
		}
		stageLines, txErr = s.postHandoffDepositAndLaunchLinesTx(txCtx, updatedHandoff, sess, launchAction.ID, now)
		return txErr
	})
	if err != nil {
		return domain.Handoff{}, domain.Action{}, nil, err
	}
	return updatedHandoff, launchAction, stageLines, nil
}

// rearbitrateSetAsideChoice replaces the stored setup of a handoff by a fresh
// arbitration at the same level when the arbitration chose it and its
// subscription is set aside now. It reports whether it did. When nothing else
// serves the level, the stored setup stays and the suspension check that follows
// refuses it as before.
func (s *Service) rearbitrateSetAsideChoice(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, prep *preparedHandoff, stored handoffParameters, level string) (bool, error) {
	if prep.LaunchChoice != domain.ChoiceOdea || sess.OwnerUserID <= 0 {
		return false, nil
	}
	_, targetAccountID, provider, accounts, err := s.handoffSpawnActionTarget(ctx, sess, *prep)
	if err != nil {
		return false, err
	}
	checkAccountID := targetAccountID
	if stored.ToolAccountID > 0 {
		id := stored.ToolAccountID
		checkAccountID = &id
	}
	if !domain.StoredChoiceNeedsArbitration(prep.LaunchChoice, checkAccountID, provider, prep.Tool, prep.Model, accounts, s.clock.Now().UTC()) {
		return false, nil
	}
	alt, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Level:       level,
		Reason:      handoff.Reason,
		TriggerKind: handoff.TriggerKind,
		UnknownRank: domain.StandardRank,
		SetupByOdea: !stored.RequesterNamed,
	})
	if errors.Is(err, domain.ErrUnavailable) {
		return false, err
	}
	if err != nil || strings.TrimSpace(alt.Tool) == "" {
		return false, nil
	}
	alt.LaunchChoice = domain.ChoiceOdea
	alt.FallbackCredit = alt.FallbackCredit || prep.FallbackCredit
	if alt.Isolation == "" {
		alt.Isolation = prep.Isolation
	}
	*prep = alt
	return true, nil
}

func (s *Service) predecessorEnded(txCtx context.Context, handoff domain.Handoff) bool {
	ended := false
	if s.sessions != nil {
		s.readForLine(txCtx, handoff.ID, "predecessor end", func(readCtx context.Context) error {
			old, err := s.sessions.GetSessionByID(readCtx, handoff.SessionID)
			if err == nil {
				ended = old.EndedAt != nil
			}
			return err
		})
	}
	return ended
}
