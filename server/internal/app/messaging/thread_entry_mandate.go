package messaging

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type CreateJoinRequestResult struct {
	ID        int64
	ThreadID  int64
	Free      bool
	Channel   string
	Warned    []string
	Reason    string
	CreatedAt time.Time
}

type RejectJoinRequestResult struct {
	ThreadID   int64
	RejectedID int64
	Warned     string
	Reason     string
}

type TakeThreadMandateResult struct {
	Thread          domain.ThreadDetail
	SystemMessageID int64
}

// CreateJoinRequest reports Free: true when the thread accepts direct joins.
func (s *Service) CreateJoinRequest(ctx context.Context, actor domain.Actor, threadID int64, rawReason string) (CreateJoinRequestResult, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || actor.AgentID <= 0 {
		return CreateJoinRequestResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only an authenticated session can submit a join request.",
			"Authenticate with X-Odea-Token and X-Odea-Session.",
		)
	}
	reason, ref := domain.ValidateJoinRequestReason(rawReason)
	if ref != nil {
		return CreateJoinRequestResult{}, ref
	}

	meta, err := s.stores.ThreadEntry.GetThreadEntryMeta(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreateJoinRequestResult{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread ID.",
			)
		}
		return CreateJoinRequestResult{}, err
	}
	if err := s.checkJoinThreadVisibility(ctx, actor, threadID, meta); err != nil {
		return CreateJoinRequestResult{}, err
	}
	if meta.State != domain.ThreadStateOpen {
		return CreateJoinRequestResult{}, domain.Conflict(
			apiv3.CodeThreadClosed,
			"Cannot request to join a closed or archived thread.",
			"Reopen the thread first if it should accept new participants.",
		)
	}

	already, err := s.stores.ThreadEntry.IsSessionThreadParticipant(ctx, threadID, actor.AgentID, actor.SessionID)
	if err != nil {
		return CreateJoinRequestResult{}, err
	}
	if already {
		return CreateJoinRequestResult{}, domain.Conflict(
			"already_participant",
			"You are already a participant in this thread.",
			"Read or post directly without requesting to join.",
		)
	}

	letsIn, err := s.planLetsIn(ctx, actor, threadID)
	if err != nil {
		return CreateJoinRequestResult{}, err
	}
	if letsIn || normalizeEntryAccess(meta.Access) == "free" {
		return CreateJoinRequestResult{
			ThreadID: threadID,
			Free:     true,
			Warned:   []string{},
		}, nil
	}

	now := s.clock.Now().UTC()
	recentCount, err := s.stores.ThreadEntry.CountRecentEntryRequests(ctx, threadID, actor.SessionID, now.Add(-1*time.Hour))
	if err != nil {
		return CreateJoinRequestResult{}, err
	}
	if recentCount > 0 {
		return CreateJoinRequestResult{}, domain.NewRefusal(
			429,
			"recent_request",
			"A join request for this thread was already sent within the last hour.",
			"Wait for the thread creator to respond before requesting again.",
		)
	}

	reqID, err := s.stores.ThreadEntry.CreateEntryRequest(ctx, threadID, actor.AgentID, actor.SessionID, reason, now)
	if err != nil {
		return CreateJoinRequestResult{}, err
	}
	channel, warned := s.notifyJoinRequestCreator(ctx, actor, threadID, meta, reason, now)
	return CreateJoinRequestResult{
		ID:        reqID,
		ThreadID:  threadID,
		Free:      false,
		Channel:   channel,
		Warned:    warned,
		Reason:    reason,
		CreatedAt: now,
	}, nil
}

func (s *Service) checkJoinThreadVisibility(ctx context.Context, actor domain.Actor, threadID int64, meta messagingports.ThreadEntryMeta) error {
	if meta.Scope == "personal" && meta.OwnerUserID != nil && *meta.OwnerUserID != actor.UserID {
		return domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Thread %d was not found.", threadID),
			"Verify the thread ID.",
		)
	}
	if meta.Scope == "team" {
		var isMember bool
		if meta.TeamID != nil {
			var err error
			isMember, err = s.stores.ThreadEntry.IsNonGuestTeamMember(ctx, *meta.TeamID, actor.UserID)
			if err != nil {
				return err
			}
		}
		if !isMember {
			return domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread ID.",
			)
		}
	}
	return nil
}

func normalizeEntryAccess(access string) string {
	switch strings.ToLower(strings.TrimSpace(access)) {
	case "", "libre", "free", "open":
		return "free"
	default:
		return access
	}
}

func (s *Service) notifyJoinRequestCreator(
	ctx context.Context,
	actor domain.Actor,
	threadID int64,
	meta messagingports.ThreadEntryMeta,
	reason string,
	now time.Time,
) (string, []string) {
	if meta.CreatedBy <= 0 {
		return "for_you", []string{}
	}
	creator, err := s.stores.ThreadEntryRequests.GetAgentIdentityByID(ctx, meta.CreatedBy)
	if err != nil && !errors.Is(err, domain.ErrNotFound) && s.logger != nil {
		s.logger.Warn("load thread creator identity for join request", "thread_id", threadID, "error", err)
	}

	warned := []string{}
	if strings.EqualFold(creator.AgentType, "human") {
		if creator.AgentName != "" {
			warned = append(warned, creator.AgentName)
		}
		return "for_you", warned
	}

	creatorHandle := creator.AgentName
	if creator.AgentName != "" && creator.MachineName != "" {
		creatorHandle = creator.AgentName + "@" + creator.MachineName
	}
	if creatorHandle != "" {
		warned = append(warned, creatorHandle)
	}

	requesterLabel := actor.Handle()
	if requesterLabel == "" {
		requesterLabel = fmt.Sprintf("session#%d", actor.SessionID)
	}
	if actor.SessionCode != "" {
		requesterLabel += "#" + actor.SessionCode
	}
	line := domain.TruncateRunes(fmt.Sprintf("%s requests to join thread #%d (%s)", requesterLabel, threadID, reason), 200)

	var toSess *int64
	if meta.CreatedSessionID != nil && *meta.CreatedSessionID > 0 {
		if open, err := s.stores.ThreadEntryRequests.IsSessionOpen(ctx, *meta.CreatedSessionID); err == nil && open { // best effort: the signal then reaches the agent, not one session
			toSess = meta.CreatedSessionID
		}
	}
	fromAgent := actor.AgentID
	if _, err := s.stores.ThreadEntryRequests.InsertSignalBreadcrumb(ctx, meta.CreatedBy, threadID, line, &fromAgent, now, toSess); err != nil && s.logger != nil {
		s.logger.Warn("insert join request signal breadcrumb", "thread_id", threadID, "error", err)
	}
	return "breadcrumb", warned
}

func (s *Service) RejectJoinRequest(ctx context.Context, actor domain.Actor, threadID int64, rawTarget, rawReason string) (RejectJoinRequestResult, error) {
	if _, err := s.loadThreadForParticipantChange(ctx, actor, threadID); err != nil {
		return RejectJoinRequestResult{}, err
	}
	pending, err := s.stores.ThreadEntryRequests.ListPendingEntryRequests(ctx, threadID)
	if err != nil {
		return RejectJoinRequestResult{}, err
	}
	if len(pending) == 0 {
		return RejectJoinRequestResult{}, domain.NotFound(
			apiv3.CodeNotFound,
			"No pending join request found for this thread.",
			"There is no open join request to reject.",
		)
	}

	chosen, err := matchPendingEntryRequest(pending, strings.TrimSpace(rawTarget))
	if err != nil {
		return RejectJoinRequestResult{}, err
	}
	reason, decisionNote, ref := domain.PrepareEntryRequestRejectionReason(actor, rawReason)
	if ref != nil {
		return RejectJoinRequestResult{}, ref
	}
	if _, err := s.rejectEntryRequest(ctx, actor, threadID, messagingports.EntryRequestRow{
		ID: chosen.ID, AgentID: chosen.AgentID, SessionID: chosen.SessionID,
	}, reason, decisionNote); err != nil {
		return RejectJoinRequestResult{}, err
	}

	return RejectJoinRequestResult{
		ThreadID:   threadID,
		RejectedID: chosen.ID,
		Warned:     chosen.AgentName + "@" + chosen.MachineName + "#" + chosen.SessionCode,
		Reason:     reason,
	}, nil
}

func (s *Service) RejectJoinRequestByID(ctx context.Context, actor domain.Actor, requestID int64, rawReason string) (domain.RejectedEntryRequest, error) {
	req, err := s.loadJoinRequestToAnswer(ctx, actor, requestID)
	if err != nil {
		return domain.RejectedEntryRequest{}, err
	}
	reason, decisionNote, ref := domain.PrepareEntryRequestRejectionReason(actor, rawReason)
	if ref != nil {
		return domain.RejectedEntryRequest{}, ref
	}
	breadcrumbID, err := s.rejectEntryRequest(ctx, actor, req.ThreadID, req, reason, decisionNote)
	if err != nil {
		return domain.RejectedEntryRequest{}, err
	}
	return domain.RejectedEntryRequest{ThreadID: req.ThreadID, SessionID: req.SessionID, MachineID: req.MachineID, BreadcrumbID: breadcrumbID}, nil
}

func (s *Service) DismissJoinRequestByID(ctx context.Context, actor domain.Actor, requestID int64) error {
	req, err := s.loadJoinRequestToAnswer(ctx, actor, requestID)
	if err != nil {
		return err
	}
	dismissed, err := s.stores.ThreadEntryRequests.DismissPendingEntryRequest(ctx, req.ID, actor.UserID)
	if err != nil {
		return err
	}
	if !dismissed {
		return joinRequestNotFound()
	}
	return nil
}

func (s *Service) loadJoinRequestToAnswer(ctx context.Context, actor domain.Actor, requestID int64) (messagingports.EntryRequestRow, error) {
	req, err := s.stores.ThreadState.GetPendingEntryRequest(ctx, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return messagingports.EntryRequestRow{}, joinRequestNotFound()
		}
		return messagingports.EntryRequestRow{}, err
	}
	if _, err := s.loadOperableThread(ctx, actor, req.ThreadID, domain.ThreadActionManageParticipants); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return messagingports.EntryRequestRow{}, joinRequestNotFound()
		}
		return messagingports.EntryRequestRow{}, err
	}
	return req, nil
}

func joinRequestNotFound() *domain.Refusal {
	return domain.NotFound(apiv3.CodeNotFound, "Join request not found.", "Verify request_id.")
}

func (s *Service) rejectEntryRequest(ctx context.Context, actor domain.Actor, threadID int64, req messagingports.EntryRequestRow, reason string, decisionNote *string) (int64, error) {
	var decidedBy, fromAgent *int64
	if actor.UserID > 0 {
		uid := actor.UserID
		decidedBy = &uid
	}
	if actor.AgentID > 0 {
		aid := actor.AgentID
		fromAgent = &aid
	}
	var breadcrumbID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		rejected, txErr := s.stores.ThreadEntryRequests.RejectPendingEntryRequest(txCtx, req.ID, decidedBy, decisionNote)
		if txErr != nil {
			return txErr
		}
		if !rejected {
			return joinRequestNotFound()
		}
		toSession := req.SessionID
		breadcrumbID, txErr = s.stores.ThreadEntryRequests.InsertSignalBreadcrumb(txCtx, req.AgentID, threadID, domain.EntryRequestRejectedLine(threadID, reason), fromAgent, s.clock.Now().UTC(), &toSession)
		return txErr
	})
	if err != nil {
		return 0, err
	}
	return breadcrumbID, nil
}

func matchPendingEntryRequest(pending []messagingports.PendingEntryRequestRow, target string) (messagingports.PendingEntryRequestRow, error) {
	if target == "" {
		if len(pending) > 1 {
			return messagingports.PendingEntryRequestRow{}, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Multiple join requests are pending; specify which one to reject.",
				"Pass 'target' with the requester's #<code>, handle, or request ID.",
				apiv3.FieldProblem{Name: "target", Problem: "required when multiple join requests are pending"},
			)
		}
		return pending[0], nil
	}

	targetLower := strings.ToLower(target)
	codeOnly := ""
	if strings.HasPrefix(targetLower, "#") {
		codeOnly = strings.TrimSpace(targetLower[1:])
	}
	targetNum, numErr := strconv.ParseInt(target, 10, 64)

	var matches []messagingports.PendingEntryRequestRow
	for _, pr := range pending {
		if entryRequestMatchesTarget(pr, targetLower, codeOnly, targetNum, numErr == nil) {
			matches = append(matches, pr)
		}
	}
	if len(matches) > 1 {
		items := make([]string, 0, len(matches))
		for _, pr := range matches {
			item := pr.AgentName + "@" + pr.MachineName + "#" + pr.SessionCode
			if pr.SessionRole != "" {
				item += fmt.Sprintf(" %q", pr.SessionRole)
			}
			items = append(items, item)
		}
		return messagingports.PendingEntryRequestRow{}, domain.InvalidInput(
			apiv3.CodeAmbiguousTarget,
			fmt.Sprintf("%q matches %d pending join requests.", target, len(matches)),
			"Pass 'target' as #<code> of one requester: "+strings.Join(items, ", ")+".",
			apiv3.FieldProblem{Name: "target", Problem: "ambiguous"},
		)
	}
	if len(matches) == 0 {
		return messagingports.PendingEntryRequestRow{}, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("No pending join request matched %q.", target),
			"Verify the requester's #<code>, handle, or request ID.",
		)
	}
	return matches[0], nil
}

func entryRequestMatchesTarget(pr messagingports.PendingEntryRequestRow, targetLower, codeOnly string, targetNum int64, hasNum bool) bool {
	if hasNum && (pr.ID == targetNum || pr.SessionID == targetNum) {
		return true
	}
	codeLower := strings.ToLower(pr.SessionCode)
	if codeLower == targetLower || (codeOnly != "" && codeLower == codeOnly) {
		return true
	}
	if pr.SessionRole != "" && strings.ToLower(pr.SessionRole) == targetLower {
		return true
	}
	handle := strings.ToLower(pr.AgentName + "@" + pr.MachineName)
	return handle == targetLower ||
		handle+"#"+codeLower == targetLower ||
		strings.ToLower(pr.AgentName) == targetLower
}

func (s *Service) TakeThreadMandate(ctx context.Context, actor domain.Actor, threadID int64, rawHumanSpokeAt, rawLine string) (TakeThreadMandateResult, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || actor.AgentID <= 0 {
		return TakeThreadMandateResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only an authenticated participating session can take the thread mandate.",
			"Authenticate with X-Odea-Token and X-Odea-Session.",
		)
	}

	now := s.clock.Now().UTC()
	line, spokeAt, err := validateMandateLineAndTime(rawLine, rawHumanSpokeAt, now)
	if err != nil {
		return TakeThreadMandateResult{}, err
	}

	holderLabel := actor.Handle()
	if holderLabel == "" {
		holderLabel = fmt.Sprintf("session#%d", actor.SessionID)
	}
	sysText := fmt.Sprintf("%s took the thread mandate: %s", holderLabel, line)
	_, eventDataJSON, err := domain.EncodeEventFields(domain.MandateEvent{
		Actor:        domain.AgentEventActor(holderLabel),
		HumanSpokeAt: spokeAt.Format(time.RFC3339),
		Line:         line,
	})
	if err != nil {
		return TakeThreadMandateResult{}, err
	}

	params := messagingports.TakeThreadMandateTxParams{
		ThreadID:       threadID,
		ActorAgentID:   actor.AgentID,
		ActorSessionID: actor.SessionID,
		SpokeAt:        spokeAt,
		Line:           line,
		DecisionText:   domain.TruncateRunes(line, 500),
		SysText:        sysText,
		EventDataJSON:  eventDataJSON,
		Now:            now,
	}

	// Built before the transaction, whose check cannot read the store.
	outside, err := s.mandateOutsideRefusal(ctx, actor, threadID)
	if err != nil {
		return TakeThreadMandateResult{}, err
	}

	sysMsgID, err := s.stores.ThreadMandate.TakeThreadMandateTx(ctx, params, func(row messagingports.ThreadMandateLockRow) error {
		return checkMandateAllowed(outside, actor, threadID, row)
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return TakeThreadMandateResult{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread identifier.",
			)
		}
		return TakeThreadMandateResult{}, err
	}

	updated, err := s.GetThread(ctx, actor, threadID)
	if err != nil {
		return TakeThreadMandateResult{}, err
	}
	return TakeThreadMandateResult{
		Thread:          updated,
		SystemMessageID: sysMsgID,
	}, nil
}

func validateMandateLineAndTime(rawLine, rawHumanSpokeAt string, now time.Time) (string, time.Time, error) {
	line, ref := domain.ValidateMandateLine(rawLine)
	if ref != nil {
		return "", time.Time{}, ref
	}

	spokeAt := now
	if rawSpoke := strings.TrimSpace(rawHumanSpokeAt); rawSpoke != "" {
		parsed, parseErr := time.Parse(time.RFC3339Nano, rawSpoke)
		if parseErr != nil {
			return "", time.Time{}, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Field 'human_spoke_at' must be a valid RFC3339 timestamp with timezone.",
				"Provide the time the human spoke to you with its timezone.",
				apiv3.FieldProblem{Name: "human_spoke_at", Problem: "invalid_timestamp"},
			)
		}
		if parsed.After(now.Add(time.Minute)) {
			return "", time.Time{}, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Field 'human_spoke_at' cannot be in the future.",
				"Provide a timestamp in the past or present.",
				apiv3.FieldProblem{Name: "human_spoke_at", Problem: "in_future"},
			)
		}
		spokeAt = parsed.UTC()
	}
	return line, spokeAt, nil
}

func (s *Service) mandateOutsideRefusal(ctx context.Context, actor domain.Actor, threadID int64) (*domain.Refusal, error) {
	th, err := s.loadThreadForAuthorization(ctx, threadID)
	if err != nil {
		return nil, err
	}
	return s.RefuseOutsideThread(ctx, actor, th, threadNotFound(threadID))
}

func checkMandateAllowed(outside *domain.Refusal, actor domain.Actor, threadID int64, row messagingports.ThreadMandateLockRow) error {
	if !row.IsParticipant {
		return outside
	}
	if row.State == domain.ThreadStateArchived {
		return domain.Conflict(
			apiv3.CodeThreadArchived,
			"Cannot take the mandate on an archived thread.",
			"Choose an active thread.",
		)
	}
	if row.State != domain.ThreadStateOpen {
		return domain.Conflict(
			apiv3.CodeThreadClosed,
			"Cannot take the mandate on a closed thread.",
			"Reopen the thread first.",
		)
	}
	if row.PrevHolder != nil && *row.PrevHolder == actor.AgentID && (row.PrevSession == nil || *row.PrevSession == actor.SessionID) {
		return domain.Conflict(
			apiv3.RefusalCode("already_holder"),
			fmt.Sprintf("You already hold the mandate in thread %d.", threadID),
			"No mandate transfer is needed.",
		)
	}
	if row.MandateMode == "fixed" {
		return domain.Conflict(
			apiv3.CodeMandateFixed,
			"This thread has a fixed mandate that cannot be reassigned automatically.",
			"Coordinate with the current mandate holder or operator.",
		)
	}
	return nil
}
