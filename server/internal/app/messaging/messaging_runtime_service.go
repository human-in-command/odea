package messaging

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type SendBreadcrumbInput struct {
	To       string
	ThreadID int64
	Line     string
}

type SendBreadcrumbResult struct {
	Breadcrumb domain.Breadcrumb
	ToHandle   string
}

func (s *Service) makeSignal(ctx context.Context, actor domain.Actor, in SendBreadcrumbInput) (SendBreadcrumbResult, error) {
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return SendBreadcrumbResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Authentication as a session or operator is required to send breadcrumbs.",
			"Authenticate as a session or operator.",
		)
	}
	line := strings.TrimSpace(in.Line)
	if line == "" || strings.ContainsAny(line, "\r\n") || len([]rune(line)) > 200 {
		return SendBreadcrumbResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Breadcrumb line must be a single line of 1 to 200 characters.",
			"Provide a concise single-line message.",
			apiv3.FieldProblem{Name: "line", Problem: "must be single-line and 1..200 characters"},
		)
	}
	if in.ThreadID <= 0 {
		return SendBreadcrumbResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"thread_id must be a positive integer.",
			"Provide the thread identifier to reference.",
			apiv3.FieldProblem{Name: "thread_id", Problem: "required"},
		)
	}

	th, part, err := s.loadAuthorizedThread(ctx, actor, in.ThreadID, false)
	if err != nil {
		return SendBreadcrumbResult{}, err
	}
	if actor.Kind == domain.ActorSession && part == nil {
		return SendBreadcrumbResult{}, s.outsideThreadError(ctx, actor, th)
	}

	ref := strings.TrimSpace(in.To)
	if ref == "" {
		return SendBreadcrumbResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Target 'to' is required.",
			"Specify a target handle (agent@machine or agent@machine#code).",
			apiv3.FieldProblem{Name: "to", Problem: "required"},
		)
	}

	lowerRef := strings.ToLower(ref)
	if !strings.HasPrefix(lowerRef, "dispo:") && !strings.HasPrefix(lowerRef, "agent:") && !strings.ContainsAny(ref, "#@") {
		ref = "#" + ref
	}
	target, rErr := s.resolveTargetInScope(ctx, actor, ref, th.ID, th.TeamID)
	if rErr != nil {
		return SendBreadcrumbResult{}, rErr
	}
	if isHumanAgentType(target.agentType) {
		return SendBreadcrumbResult{}, domain.Conflict(
			apiv3.CodeHumanOnly,
			"Humans do not receive breadcrumbs.",
			"Address a request or question card to a human instead.",
		)
	}
	now := s.clock.Now().UTC()
	var fromAgent *int64
	if actor.AgentID > 0 {
		aid := actor.AgentID
		fromAgent = &aid
	}
	tid := th.ID
	var created domain.Breadcrumb
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		if err := s.observeTowards(txCtx, domain.AskGesture(domain.StructureGestureAlertAbove, tid, actor), target); err != nil {
			return err
		}
		created, txErr = s.stores.Conduct.CreateBreadcrumb(txCtx, domain.Breadcrumb{
			ToAgent:   target.agentID,
			ToSession: target.sessionID,
			ThreadID:  &tid,
			Kind:      "signal",
			Line:      line,
			FromAgent: fromAgent,
			CreatedAt: now,
		})
		return txErr
	})
	if err != nil {
		return SendBreadcrumbResult{}, err
	}

	if target.machineID > 0 {
		s.publishThreadEvent(ctx, th, []int64{target.machineID}, nil, domain.LiveBreadcrumbCreated{
			BreadcrumbID: created.ID, ThreadID: th.ID, ToAgentID: target.agentID,
		}, now)
	}
	return SendBreadcrumbResult{
		Breadcrumb: created,
		ToHandle:   target.handle,
	}, nil
}

type LeaveThreadResult struct {
	ThreadID        int64
	RemovedHandle   string
	Reason          string
	SystemMessageID int64
	MandateLifted   bool
	CreatorPassedTo string
	ClosedRequests  []int64
}

func (s *Service) makeDeparture(ctx context.Context, actor domain.Actor, input threadEntryInput) (LeaveThreadResult, error) {
	threadID, reason := input.ThreadID, input.Reason
	if (actor.Kind != domain.ActorSession || actor.SessionID <= 0) && actor.Kind != domain.ActorOperator {
		return LeaveThreadResult{}, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active agent session or operator account is required to leave a thread.",
			"Provide X-Odea-Session or an interface session cookie.",
		)
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 200 {
		return LeaveThreadResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Reason must be at most 200 characters.",
			"Provide a concise reason.",
			apiv3.FieldProblem{Name: "reason", Problem: "must be <= 200 characters"},
		)
	}
	now := s.clock.Now().UTC()
	result, err := s.leaveThreadTx(ctx, actor, threadID, reason, input.Confirm, now)
	if err != nil {
		return LeaveThreadResult{}, err
	}
	if result.th.State == domain.ThreadStateOpen {
		s.publishLeaveThreadEvents(ctx, result, threadID, now)
		if len(result.unblockedQuestions) > 0 && s.hibernatedWaker != nil {
			if _, wakeErr := s.hibernatedWaker.WakeHibernatedHandoffsForThread(ctx, threadID, nil); wakeErr != nil && s.logger != nil {
				s.logger.WarnContext(ctx, "wake hibernated handoffs on question unblock failed", "thread_id", threadID, "error", wakeErr)
			}
		}
	}
	return LeaveThreadResult{
		ThreadID:        threadID,
		RemovedHandle:   result.removedHandle,
		Reason:          reason,
		SystemMessageID: result.sysMsg.ID,
		MandateLifted:   result.mandateLifted,
		CreatorPassedTo: result.creatorPassedTo,
		ClosedRequests:  result.closedRequests,
	}, nil
}

type leaveThreadInTxResult struct {
	th                 domain.Thread
	leftAgentID        int64
	removedHandle      string
	sysMsg             domain.Message
	remainingParts     []domain.ThreadParticipant
	mandateLifted      bool
	creatorPassedTo    string
	unblockedQuestions []domain.QuestionUnblocked
	closedRequests     []int64
}

func (s *Service) leaveThreadTx(ctx context.Context, actor domain.Actor, threadID int64, reason string, confirm bool, now time.Time) (leaveThreadInTxResult, error) {
	var result leaveThreadInTxResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		res, txErr := s.leaveThreadInTx(txCtx, actor, threadID, reason, confirm, now)
		result = res
		return txErr
	})
	if err != nil {
		return leaveThreadInTxResult{}, err
	}
	return result, nil
}

func (s *Service) leaveThreadInTx(txCtx context.Context, actor domain.Actor, threadID int64, reason string, confirm bool, now time.Time) (leaveThreadInTxResult, error) {
	var result leaveThreadInTxResult
	th, _, txErr := s.loadAuthorizedThread(txCtx, actor, threadID, false)
	if txErr != nil {
		return result, txErr
	}
	result.th = th
	if th.State == domain.ThreadStateArchived {
		return result, domain.Conflict(
			apiv3.CodeThreadArchived,
			fmt.Sprintf("Thread %d is archived.", threadID),
			"Archived threads cannot be modified.",
		)
	}
	if err := s.stores.ThreadWrites.LockThread(txCtx, threadID); err != nil {
		return result, err
	}
	ident, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return result, err
	}
	allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, threadID)
	if err != nil {
		return result, err
	}
	leavingMode, leavingRows, remaining, agentStillPresent := leavingParticipantRows(allParts, ident)
	if len(leavingRows) == 0 {
		return result, domain.RefuseNothingToLeave(threadID)
	}
	if len(remaining) == 0 {
		return result, domain.Conflict(apiv3.CodeLastParticipant, "The last participant cannot leave a thread.", "Close the thread instead.")
	}
	if err := s.observeGesture(shared.DeferObservation(txCtx), domain.AskGesture(domain.StructureGestureLeaveThread, threadID, actor)); err != nil {
		return result, err
	}
	closedReqs, err := s.guardAndCloseLeaveRequestsInTx(txCtx, actor, threadID, ident, !agentStillPresent, confirm, now)
	if err != nil {
		return result, err
	}
	result.closedRequests = closedReqs
	coversCreator := leaveCoversCreator(th, ident, leavingMode, leavingRows, agentStillPresent)
	coversMandate := leaveCoversMandate(th, ident, leavingMode, agentStillPresent)
	if err := s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureLeaveThread, threadID, actor)); err != nil {
		return result, err
	}
	if _, err := s.stores.ParticipantWrites.RemoveParticipant(txCtx, threadID, ident.agentID, ident.sessionID); err != nil {
		return result, err
	}
	if !agentStillPresent {
		var leavingUserID *int64
		if actor.UserID > 0 {
			uid := actor.UserID
			leavingUserID = &uid
		}
		unblocked, unblockErr := s.stores.ParticipantWrites.UnblockQuestionsOnParticipantLeave(txCtx, threadID, ident.agentID, leavingUserID, now)
		if unblockErr != nil {
			return result, unblockErr
		}
		result.unblockedQuestions = unblocked
	}
	creatorPassedTo, creatorPassedAgentID, mandateLifted, err := s.applyLeaveCreatorAndMandateInTx(txCtx, threadID, remaining, coversCreator, coversMandate)
	if err != nil {
		return result, err
	}
	result.leftAgentID = ident.agentID
	result.removedHandle = ident.handle
	result.creatorPassedTo = creatorPassedTo
	result.mandateLifted = mandateLifted
	result.sysMsg, err = s.createLeaveSystemMessageInTx(txCtx, actor, th, ident, threadID, reason, creatorPassedTo, creatorPassedAgentID, coversMandate, result.unblockedQuestions, result.closedRequests, now)
	if err != nil {
		return result, err
	}
	if err := s.recordLeaveMandateDecisionInTx(txCtx, ident, threadID, result.sysMsg, coversMandate, now); err != nil {
		return result, err
	}
	result.remainingParts, txErr = s.stores.ParticipantReads.ListParticipants(txCtx, threadID)
	if txErr != nil {
		return result, txErr
	}
	return result, nil
}

// Must match the scope of RemoveParticipant.
func leavingParticipantRows(allParts []domain.ThreadParticipant, ident resolvedActorIdentity) (string, []domain.ThreadParticipant, []domain.ThreadParticipant, bool) {
	var leavingMode string
	var leavingRows []domain.ThreadParticipant
	if ident.sessionID != nil && *ident.sessionID > 0 {
		leavingMode, leavingRows = sessionLeavingRows(allParts, ident)
	} else {
		leavingMode, leavingRows = agentLeavingRows(allParts, ident)
	}
	remaining, agentStillPresent := leaveRemainingRows(allParts, leavingRows, ident.agentID)
	return leavingMode, leavingRows, remaining, agentStillPresent
}

func sessionLeavingRows(allParts []domain.ThreadParticipant, ident resolvedActorIdentity) (string, []domain.ThreadParticipant) {
	var leavingRows []domain.ThreadParticipant
	for _, p := range allParts {
		if p.AgentID == ident.agentID && p.SessionID != nil && *p.SessionID == *ident.sessionID {
			leavingRows = append(leavingRows, p)
		}
	}
	if len(leavingRows) > 0 {
		return "session", leavingRows
	}
	for _, p := range allParts {
		if p.AgentID == ident.agentID && p.SessionID == nil {
			leavingRows = append(leavingRows, p)
		}
	}
	if len(leavingRows) > 0 {
		return "agent_line", leavingRows
	}
	return "", leavingRows
}

func agentLeavingRows(allParts []domain.ThreadParticipant, ident resolvedActorIdentity) (string, []domain.ThreadParticipant) {
	var leavingRows []domain.ThreadParticipant
	for _, p := range allParts {
		if p.AgentID == ident.agentID {
			leavingRows = append(leavingRows, p)
		}
	}
	if len(leavingRows) > 0 {
		return "agent", leavingRows
	}
	return "", leavingRows
}

func leaveRemainingRows(allParts, leavingRows []domain.ThreadParticipant, agentID int64) ([]domain.ThreadParticipant, bool) {
	leavingIDs := make(map[int64]struct{}, len(leavingRows))
	for _, p := range leavingRows {
		leavingIDs[p.ID] = struct{}{}
	}
	var remaining []domain.ThreadParticipant
	agentStillPresent := false
	for _, p := range allParts {
		if _, isLeaving := leavingIDs[p.ID]; isLeaving {
			continue
		}
		remaining = append(remaining, p)
		if p.AgentID == agentID {
			agentStillPresent = true
		}
	}
	return remaining, agentStillPresent
}

func leaveCoversCreator(th domain.Thread, ident resolvedActorIdentity, leavingMode string, leavingRows []domain.ThreadParticipant, agentStillPresent bool) bool {
	if th.CreatedBy <= 0 {
		return false
	}
	for _, p := range leavingRows {
		if p.Role == string(domain.ParticipantRoleCreator) {
			return true
		}
	}
	if th.CreatedBy != ident.agentID {
		return false
	}
	if th.CreatedSession == nil {
		return leavingMode == "agent" || leavingMode == "agent_line" || !agentStillPresent
	}
	return ident.sessionID != nil && *th.CreatedSession == *ident.sessionID
}

func leaveCoversMandate(th domain.Thread, ident resolvedActorIdentity, leavingMode string, agentStillPresent bool) bool {
	if th.MandateHolder == nil || *th.MandateHolder != ident.agentID {
		return false
	}
	switch {
	case leavingMode == "agent":
		return true
	case th.MandateSession == nil:
		return leavingMode == "agent_line" || !agentStillPresent
	case ident.sessionID != nil:
		return *th.MandateSession == *ident.sessionID
	}
	return false
}

func (s *Service) applyLeaveCreatorAndMandateInTx(txCtx context.Context, threadID int64, remaining []domain.ThreadParticipant, coversCreator, coversMandate bool) (string, int64, bool, error) {
	var creatorPassedTo string
	var creatorPassedAgentID int64
	if coversCreator {
		if succ, ok := domain.ChooseSuccessor(remaining); ok {
			if err := s.stores.ThreadLifecycle.TransferThreadCreator(txCtx, threadID, succ.AgentID, succ.SessionID); err != nil {
				return "", 0, false, err
			}
			creatorPassedTo = succ.DisplayRef()
			creatorPassedAgentID = succ.AgentID
		}
	}
	mandateLifted := false
	if coversMandate {
		if err := s.stores.ThreadLifecycle.ClearThreadMandate(txCtx, threadID); err != nil {
			return "", 0, false, err
		}
		mandateLifted = true
	}
	return creatorPassedTo, creatorPassedAgentID, mandateLifted, nil
}

func (s *Service) createLeaveSystemMessageInTx(txCtx context.Context, actor domain.Actor, th domain.Thread, ident resolvedActorIdentity, threadID int64, reason, creatorPassedTo string, creatorPassedAgentID int64, coversMandate bool, unblocked []domain.QuestionUnblocked, closedRequests []int64, now time.Time) (domain.Message, error) {
	if th.State != domain.ThreadStateOpen {
		return domain.Message{}, nil
	}
	var unblockedIDs []int64
	if len(unblocked) > 0 {
		unblockedIDs = make([]int64, len(unblocked))
		for idx, item := range unblocked {
			unblockedIDs[idx] = item.RequestID
		}
	}
	// The session that leaves, so the line reads its role and not another's (#943).
	leftEvent := domain.LeftEvent{
		Actor:              domain.EventActorOf(actor, ident.handle),
		AgentID:            ident.agentID,
		CreatorAgentID:     creatorPassedAgentID,
		Creator:            creatorPassedTo,
		MandateLifted:      coversMandate,
		Reason:             reason,
		SessionID:          lineSessionID(ident.sessionID),
		UnblockedQuestions: unblockedIDs,
		Who:                ident.handle,
	}
	event, evData, err := domain.EncodeEventFields(leftEvent)
	if err != nil {
		return domain.Message{}, err
	}

	content := fmt.Sprintf("%s left the thread.", ident.handle)
	if reason != "" {
		content = fmt.Sprintf("%s left the thread — reason: %s", ident.handle, reason)
	}
	if creatorPassedTo != "" {
		content += fmt.Sprintf(" Creator role transferred to %s.", creatorPassedTo)
	}
	if coversMandate {
		content += " Mandate lifted."
	}
	if note := domain.FormatQuestionLeaveUnblockNote(unblocked); note != "" {
		content += " " + note
	}
	if len(closedRequests) > 0 {
		content += fmt.Sprintf(" Closed %d open request(s) without answer.", len(closedRequests))
	}

	aid := ident.agentID
	sysMsg, txErr := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        threadID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &aid,
		CausedBySession: ident.sessionID,
		Content:         content,
		Event:           event,
		EventData:       evData,
		CreatedAt:       now,
	})
	if txErr != nil {
		return domain.Message{}, txErr
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, threadID, &sysMsg.ID, now); err != nil {
		return domain.Message{}, err
	}
	return sysMsg, nil
}

func (s *Service) recordLeaveMandateDecisionInTx(txCtx context.Context, ident resolvedActorIdentity, threadID int64, sysMsg domain.Message, coversMandate bool, now time.Time) error {
	if !coversMandate {
		return nil
	}
	var msgIDPtr *int64
	if sysMsg.ID > 0 {
		id := sysMsg.ID
		msgIDPtr = &id
	}
	_, err := s.stores.Conduct.CreateDecision(txCtx, domain.Decision{
		ThreadID:    threadID,
		Kind:        "mandate",
		Text:        fmt.Sprintf("Mandate lifted: %s left the thread.", ident.handle),
		SaidByHuman: false,
		MessageID:   msgIDPtr,
		CreatedAt:   now,
	})
	return err
}

func (s *Service) publishLeaveThreadEvents(ctx context.Context, result leaveThreadInTxResult, threadID int64, now time.Time) {
	machines, users := collectAudience(result.th, result.remainingParts)
	s.publishThreadEvent(ctx, result.th, machines, users, domain.LiveParticipantLeft{
		ThreadID: threadID, AgentID: result.leftAgentID, SystemMessageID: result.sysMsg.ID,
	}, now)
	if result.sysMsg.ID > 0 {
		s.publishThreadEvent(ctx, result.th, machines, users, domain.LiveMessageCreated{
			ThreadID: threadID, MessageID: result.sysMsg.ID, Kind: string(domain.MessageKindSystem),
		}, now)
	}
	for _, reqID := range result.closedRequests {
		s.publishThreadEvent(ctx, result.th, machines, users, domain.LiveRequestStatusChanged{
			ThreadID: threadID, RequestID: reqID, State: domain.RequestStateClosedWithoutAnswer,
		}, now)
	}
}

func (s *Service) guardAndCloseLeaveRequestsInTx(
	txCtx context.Context,
	actor domain.Actor,
	threadID int64,
	ident resolvedActorIdentity,
	includeNullSession, confirm bool,
	now time.Time,
) ([]int64, error) {
	if actor.Kind != domain.ActorSession || ident.sessionID == nil || *ident.sessionID <= 0 || s.stores.RequestLeave == nil {
		return nil, nil
	}
	if !confirm {
		openIDs, err := s.stores.RequestLeave.ListOpenRequestsForLeavingSession(txCtx, threadID, ident.agentID, ident.sessionID, includeNullSession)
		if err != nil {
			return nil, err
		}
		if ref := domain.ValidateLeaveThreadRequests(threadID, openIDs, false); ref != nil {
			return nil, ref
		}
		return nil, nil
	}
	closedRows, err := s.stores.RequestLeave.CloseOpenRequestsOnLeave(
		txCtx, threadID, ident.agentID, ident.sessionID, includeNullSession, domain.RequestClosedCauseLeftThread, now,
	)
	if err != nil {
		return nil, err
	}
	return s.notifyClosedLeaveRequestsInTx(txCtx, threadID, ident, closedRows, now)
}

func (s *Service) notifyClosedLeaveRequestsInTx(
	txCtx context.Context,
	threadID int64,
	ident resolvedActorIdentity,
	closedRows []messagingports.ClosedSessionRequest,
	now time.Time,
) ([]int64, error) {
	seenIDs := make(map[int64]struct{}, len(closedRows))
	closedIDs := make([]int64, 0, len(closedRows))
	type authorKey struct {
		agentID   int64
		sessionID int64
	}
	byAuthor := make(map[authorKey][]int64)
	var authorOrder []authorKey
	for _, row := range closedRows {
		if _, ok := seenIDs[row.MessageID]; !ok {
			seenIDs[row.MessageID] = struct{}{}
			closedIDs = append(closedIDs, row.MessageID)
		}
		sameAuthorSession := row.AuthorAgentID == ident.agentID &&
			(row.AuthorSessionID == nil || ident.sessionID == nil || *row.AuthorSessionID == *ident.sessionID)
		if row.AuthorAgentID <= 0 || sameAuthorSession || domain.IsHumanAgentType(row.AuthorAgentType) {
			continue
		}
		var sessID int64
		if row.AuthorSessionID != nil {
			sessID = *row.AuthorSessionID
		}
		ak := authorKey{agentID: row.AuthorAgentID, sessionID: sessID}
		if _, ok := byAuthor[ak]; !ok {
			authorOrder = append(authorOrder, ak)
		}
		byAuthor[ak] = append(byAuthor[ak], row.MessageID)
	}
	if s.stores.Conduct == nil {
		return closedIDs, nil
	}
	fromAgent := ident.agentID
	for _, ak := range authorOrder {
		var toSess *int64
		if ak.sessionID > 0 {
			sid := ak.sessionID
			toSess = &sid
		}
		line := domain.TruncateRunes(fmt.Sprintf("%s left thread #%d without answering %d request(s)", ident.handle, threadID, len(byAuthor[ak])), 200)
		if _, err := s.stores.Conduct.CreateBreadcrumb(txCtx, domain.Breadcrumb{
			ToAgent:   ak.agentID,
			ToSession: toSess,
			FromAgent: &fromAgent,
			ThreadID:  &threadID,
			Kind:      domain.BreadcrumbKindSignal,
			Line:      line,
			CreatedAt: now,
		}); err != nil {
			return nil, err
		}
	}
	return closedIDs, nil
}
