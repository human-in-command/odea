package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type RemoveParticipantResult struct {
	ThreadID        int64
	RemovedAgentID  int64
	RemovedHandle   string
	SystemMessageID int64
}

func (s *Service) makeRemoval(ctx context.Context, actor domain.Actor, input participantRemovalInput) (RemoveParticipantResult, error) {
	threadID := input.ThreadID
	th, err := s.loadRemovableThread(ctx, actor, threadID)
	if err != nil {
		return RemoveParticipantResult{}, err
	}
	ref := strings.TrimSpace(input.AgentRef)
	if ref == "" {
		return RemoveParticipantResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Target agent reference is required.",
			"Provide 'agent' (handle@machine or handle@machine#code).",
			apiv3.FieldProblem{Name: "agent", Problem: "required"},
		)
	}
	currentParts, err := s.stores.ParticipantReads.ListParticipants(ctx, threadID)
	if err != nil {
		return RemoveParticipantResult{}, err
	}
	target, err := s.resolveRemoveTarget(ctx, actor, th, ref, currentParts)
	if err != nil {
		return RemoveParticipantResult{}, err
	}
	if isHumanAgentType(target.agentType) {
		return RemoveParticipantResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Human participants cannot be removed from a thread.",
			"Only agent participants can be removed.",
		)
	}
	// Only the agent's owner or the thread creator may remove an agent from a thread.
	creatorOwnerUserID, err := s.removeTargetCreatorOwner(ctx, th, currentParts)
	if err != nil {
		return RemoveParticipantResult{}, err
	}
	isAgentOwner := actor.UserID > 0 && target.ownerUserID > 0 && actor.UserID == target.ownerUserID
	isThreadCreator := actor.UserID > 0 && creatorOwnerUserID > 0 && actor.UserID == creatorOwnerUserID
	if !isAgentOwner && !isThreadCreator {
		return RemoveParticipantResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only the agent's owner or the thread creator can remove this agent from the thread.",
			"Ask the agent's owner or the thread creator to remove it, or close the thread.",
		)
	}
	now := s.clock.Now().UTC()
	sysMsg, remainingParts, err := s.removeParticipantTx(ctx, actor, th, threadID, target, now)
	if err != nil {
		return RemoveParticipantResult{}, err
	}
	machines, users := collectAudience(th, remainingParts)
	s.publishThreadEvent(ctx, th, machines, users, domain.LiveParticipantRemoved{
		ThreadID: threadID, AgentID: target.agentID, SystemMessageID: sysMsg.ID,
	}, now)
	return RemoveParticipantResult{
		ThreadID:        threadID,
		RemovedAgentID:  target.agentID,
		RemovedHandle:   target.handle,
		SystemMessageID: sysMsg.ID,
	}, nil
}

func (s *Service) loadRemovableThread(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, error) {
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return domain.Thread{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Authentication as a session or operator is required to remove a participant.",
			"Authenticate as a thread participant or operator.",
		)
	}
	th, part, err := s.loadAuthorizedThread(ctx, actor, threadID, true)
	if err != nil {
		return domain.Thread{}, err
	}
	if th.State != domain.ThreadStateOpen {
		return domain.Thread{}, domain.Conflict(
			apiv3.CodeThreadClosed,
			fmt.Sprintf("Thread %d is not open.", threadID),
			"Reopen the thread before modifying participants.",
		)
	}
	if actor.Kind == domain.ActorSession && part == nil {
		return domain.Thread{}, s.outsideThreadError(ctx, actor, th)
	}
	return th, nil
}

type removeParticipantTarget struct {
	agentID     int64
	sessionID   *int64
	handle      string
	displayRef  string
	agentType   string
	ownerUserID int64
}

func (s *Service) resolveRemoveTarget(ctx context.Context, actor domain.Actor, th domain.Thread, ref string, currentParts []domain.ThreadParticipant) (removeParticipantTarget, error) {
	if idx := strings.IndexByte(ref, '#'); idx >= 0 {
		return s.resolveRemoveTargetByCode(ctx, actor, ref, strings.TrimSpace(ref[:idx]), strings.TrimSpace(ref[idx+1:]), currentParts)
	}
	if at := strings.IndexByte(ref, '@'); at > 0 {
		return s.resolveRemoveTargetByAddress(ctx, actor, ref, strings.TrimSpace(ref[:at]), strings.TrimSpace(ref[at+1:]), currentParts)
	}
	if agentID, ok := domain.ParsePublicAgentRef(ref); ok {
		return removeTargetByAgentID(currentParts, agentID, ref)
	}
	if strings.HasPrefix(strings.ToLower(ref), "dispo:") {
		return s.resolveRemoveTargetDispo(ctx, actor, th, ref, currentParts)
	}
	return removeTargetByName(currentParts, ref)
}

func (s *Service) resolveRemoveTargetByCode(ctx context.Context, actor domain.Actor, ref, prefix, code string, currentParts []domain.ThreadParticipant) (removeParticipantTarget, error) {
	if code == "" {
		return removeParticipantTarget{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Target session code is required after '#'.",
			"Provide a valid agent handle or session code.",
			apiv3.FieldProblem{Name: "agent", Problem: "invalid handle format"},
		)
	}
	for _, p := range currentParts {
		if p.SessionID == nil || !strings.EqualFold(p.SessionCode, code) {
			continue
		}
		if prefix != "" && !strings.EqualFold(p.Handle(), prefix) && !strings.EqualFold(p.AgentName, prefix) {
			continue
		}
		sid := *p.SessionID
		return removeParticipantTarget{
			agentID:     p.AgentID,
			sessionID:   &sid,
			handle:      p.Ref(),
			displayRef:  p.DisplayRef(),
			agentType:   p.AgentType,
			ownerUserID: p.OwnerUserID,
		}, nil
	}
	sess, err := s.stores.AgentResolution.ResolveSessionByCode(ctx, actor.UserID, code)
	if err != nil {
		return removeParticipantTarget{}, domain.NotFound(
			apiv3.CodeUnknownSession,
			fmt.Sprintf("Target session %q was not found.", ref),
			"Verify the target session code.",
		)
	}
	sid := sess.ID
	displayRef := sess.Handle()
	if role := strings.TrimSpace(sess.Role); role != "" {
		displayRef = sess.Handle() + "#" + role
	}
	return removeParticipantTarget{
		agentID:     sess.AgentID,
		sessionID:   &sid,
		handle:      sess.Handle(),
		displayRef:  displayRef,
		agentType:   sess.AgentType,
		ownerUserID: sess.OwnerUserID,
	}, nil
}

func (s *Service) resolveRemoveTargetByAddress(ctx context.Context, actor domain.Actor, ref, agentName, machineName string, currentParts []domain.ThreadParticipant) (removeParticipantTarget, error) {
	var matches []domain.ThreadParticipant
	for _, p := range currentParts {
		if strings.EqualFold(p.AgentName, agentName) && strings.EqualFold(p.MachineName, machineName) {
			matches = append(matches, p)
		}
	}
	if len(matches) > 1 && !isHumanAgentType(matches[0].AgentType) {
		items := make([]string, 0, len(matches))
		for _, p := range matches {
			item := p.Ref()
			if role := strings.TrimSpace(p.SessionRole); role != "" {
				item += fmt.Sprintf(" %q", role)
			}
			items = append(items, item)
		}
		return removeParticipantTarget{}, domain.InvalidInput(
			apiv3.CodeAmbiguousTarget,
			fmt.Sprintf("%s@%s has %d sessions in this thread; a bare agent address is ambiguous.", agentName, machineName, len(matches)),
			"Remove one session explicitly with its #<code>: "+strings.Join(items, ", ")+".",
		)
	}
	if len(matches) >= 1 {
		p := matches[0]
		target := removeParticipantTarget{
			agentID:     p.AgentID,
			handle:      p.Handle(),
			displayRef:  p.DisplayRef(),
			agentType:   p.AgentType,
			ownerUserID: p.OwnerUserID,
		}
		if p.SessionID != nil && !isHumanAgentType(p.AgentType) {
			sid := *p.SessionID
			target.sessionID = &sid
		}
		return target, nil
	}
	ag, machName, err := s.stores.AgentResolution.ResolveAgentByHandle(ctx, actor.UserID, agentName, machineName)
	if err != nil {
		return removeParticipantTarget{}, domain.NotFound(
			apiv3.CodeNoRecipient,
			fmt.Sprintf("Target agent %q was not found.", ref),
			"Verify the target handle.",
		)
	}
	target := removeParticipantTarget{
		agentID:   ag.ID,
		handle:    ag.Name + "@" + machName,
		agentType: ag.AgentType,
	}
	target.displayRef = target.handle
	if ag.UserID != nil {
		target.ownerUserID = *ag.UserID
	}
	return target, nil
}

func removeTargetByAgentID(currentParts []domain.ThreadParticipant, agentID int64, ref string) (removeParticipantTarget, error) {
	for _, p := range currentParts {
		if p.AgentID != agentID {
			continue
		}
		target := removeParticipantTarget{
			agentID:     p.AgentID,
			handle:      p.Handle(),
			displayRef:  p.DisplayRef(),
			agentType:   p.AgentType,
			ownerUserID: p.OwnerUserID,
		}
		if p.SessionID != nil && !isHumanAgentType(p.AgentType) {
			sid := *p.SessionID
			target.sessionID = &sid
		}
		return target, nil
	}
	return removeParticipantTarget{}, domain.NotFound(
		apiv3.CodeNoRecipient,
		fmt.Sprintf("Target agent %q was not found in this thread.", ref),
		"Verify the participant reference.",
	)
}

func (s *Service) resolveRemoveTargetDispo(ctx context.Context, actor domain.Actor, th domain.Thread, ref string, currentParts []domain.ThreadParticipant) (removeParticipantTarget, error) {
	if th.TeamID != nil && *th.TeamID > 0 {
		if t, tErr := s.resolveTargetInScope(ctx, actor, ref, th.ID, th.TeamID); tErr == nil {
			for _, p := range currentParts {
				if p.AgentID == t.agentID {
					target := removeParticipantTarget{
						agentID:     p.AgentID,
						handle:      p.Handle(),
						displayRef:  p.DisplayRef(),
						agentType:   p.AgentType,
						ownerUserID: p.OwnerUserID,
					}
					if p.SessionID != nil && !isHumanAgentType(p.AgentType) {
						sid := *p.SessionID
						target.sessionID = &sid
					}
					return target, nil
				}
			}
		}
	}
	return removeParticipantTarget{}, domain.NotFound(
		apiv3.CodeNoRecipient,
		fmt.Sprintf("Target agent %q was not found in this thread.", ref),
		"Verify the participant reference.",
	)
}

func removeTargetByName(currentParts []domain.ThreadParticipant, ref string) (removeParticipantTarget, error) {
	for _, p := range currentParts {
		if !strings.EqualFold(p.AgentName, ref) {
			continue
		}
		return removeParticipantTarget{
			agentID:     p.AgentID,
			handle:      p.Handle(),
			displayRef:  p.DisplayRef(),
			agentType:   p.AgentType,
			ownerUserID: p.OwnerUserID,
		}, nil
	}
	return removeParticipantTarget{}, domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Target agent reference must be formatted as name@machine or name@machine#code.",
		"Provide a valid agent handle.",
		apiv3.FieldProblem{Name: "agent", Problem: "invalid handle format"},
	)
}

func (s *Service) removeTargetCreatorOwner(ctx context.Context, th domain.Thread, currentParts []domain.ThreadParticipant) (int64, error) {
	if th.OwnerUserID != nil && *th.OwnerUserID > 0 {
		return *th.OwnerUserID, nil
	}
	if th.CreatedBy <= 0 {
		return 0, nil
	}
	for _, p := range currentParts {
		if p.AgentID == th.CreatedBy && p.OwnerUserID > 0 {
			return p.OwnerUserID, nil
		}
	}
	ownerID, ownerErr := s.stores.AgentIdentity.GetAgentOwnerUserID(ctx, th.CreatedBy)
	if errors.Is(ownerErr, domain.ErrNotFound) {
		return 0, nil
	}
	return ownerID, ownerErr
}

func (s *Service) removeParticipantTx(ctx context.Context, actor domain.Actor, th domain.Thread, threadID int64, target removeParticipantTarget, now time.Time) (domain.Message, []domain.ThreadParticipant, error) {
	var sysMsg domain.Message
	var remainingParts []domain.ThreadParticipant
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		msg, parts, txErr := s.removeParticipantInTx(txCtx, actor, th, threadID, target, now)
		sysMsg = msg
		remainingParts = parts
		return txErr
	})
	if err != nil {
		return domain.Message{}, nil, err
	}
	return sysMsg, remainingParts, nil
}

func (s *Service) removeParticipantInTx(txCtx context.Context, actor domain.Actor, th domain.Thread, threadID int64, target removeParticipantTarget, now time.Time) (domain.Message, []domain.ThreadParticipant, error) {
	if err := s.stores.ThreadWrites.LockThread(txCtx, threadID); err != nil {
		return domain.Message{}, nil, err
	}
	count, err := s.stores.ParticipantReads.CountThreadParticipants(txCtx, threadID)
	if err != nil {
		return domain.Message{}, nil, err
	}
	if count <= 1 {
		return domain.Message{}, nil, domain.Conflict(
			apiv3.CodeAlreadyRemoved,
			"Cannot remove the last participant of a thread.",
			"Close the thread instead.",
		)
	}
	if err := s.observeTowards(txCtx, domain.AskGesture(domain.StructureGestureLeaveThread, threadID, actor), resolvedTarget{agentID: target.agentID, sessionID: target.sessionID}); err != nil {
		return domain.Message{}, nil, err
	}
	removed, err := s.stores.ParticipantWrites.RemoveParticipant(txCtx, threadID, target.agentID, target.sessionID)
	if err != nil {
		return domain.Message{}, nil, err
	}
	if removed == 0 {
		return domain.Message{}, nil, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("%s is not a participant in thread %d.", target.handle, threadID),
			"Verify the participant list.",
		)
	}
	ident, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.Message{}, nil, err
	}
	aid := ident.agentID
	targetDisplayRef := target.displayRef
	if targetDisplayRef == "" {
		targetDisplayRef = target.handle
	}
	removedEvent, evPayload, err := domain.EncodeEventFields(domain.RemovedEvent{
		Actor:       domain.EventActorOf(actor, ident.handle),
		AgentID:     target.agentID,
		ByAgentID:   aid,
		BySessionID: lineSessionID(ident.sessionID),
		SessionID:   lineSessionID(target.sessionID),
		Cause:       domain.RemoveCauseRequested,
		Removed:     targetDisplayRef,
	})
	if err != nil {
		return domain.Message{}, nil, err
	}
	sysMsg, txErr := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        threadID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &aid,
		CausedBySession: ident.sessionID,
		Content:         fmt.Sprintf("%s removed %s from the thread.", ident.handle, targetDisplayRef),
		Event:           removedEvent,
		EventData:       evPayload,
		CreatedAt:       now,
	})
	if txErr != nil {
		return domain.Message{}, nil, txErr
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, threadID, &sysMsg.ID, now); err != nil {
		return domain.Message{}, nil, err
	}
	remainingParts, txErr := s.stores.ParticipantReads.ListParticipants(txCtx, threadID)
	if txErr != nil {
		return domain.Message{}, nil, txErr
	}
	return sysMsg, remainingParts, nil
}
