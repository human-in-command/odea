package messaging

// Message lists, requests and reactions.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func messageNotFoundError(messageID int64) error {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Message %d was not found.", messageID),
		"Verify the message identifier.",
	)
}

func (s *Service) GetSingleMessage(ctx context.Context, actor domain.Actor, messageID int64, includeHidden bool) (SingleMessageResult, error) {
	if !actor.IsAuthenticated() {
		return SingleMessageResult{}, domain.ErrUnauthorized
	}
	switch actor.Kind {
	case domain.ActorSession, domain.ActorOperator:
	case domain.ActorMachine:
		return SingleMessageResult{}, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active session header is required to read a message.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		)
	default:
		return SingleMessageResult{}, domain.Forbidden(
			apiv3.CodeOutOfScope,
			"This credential does not give access to messages.",
			"Read the message with the access you were given.",
		)
	}
	msg, err := s.stores.MessageReads.GetMessage(ctx, messageID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return SingleMessageResult{}, messageNotFoundError(messageID)
		}
		return SingleMessageResult{}, err
	}
	thread, access, err := s.AuthorizeThreadContent(ctx, actor, msg.ThreadID)
	if err != nil {
		var ref *domain.Refusal
		if errors.Is(err, domain.ErrNotFound) || (errors.As(err, &ref) && (ref.Status == 404 || ref.Status == 403)) {
			return SingleMessageResult{}, messageNotFoundError(messageID)
		}
		return SingleMessageResult{}, err
	}
	if !access.CanReadMessage(msg.ID) {
		return SingleMessageResult{}, messageNotFoundError(messageID)
	}
	if msg.ArchivedAt != nil && !includeHidden {
		msg.Content = ""
		msg.Summary = ""
	}
	msgs := []domain.Message{msg}
	if err := s.enrichMessages(ctx, msgs); err != nil {
		return SingleMessageResult{}, err
	}
	return SingleMessageResult{
		Message:   msgs[0],
		Thread:    thread,
		ReadsFrom: access.ReadsFrom,
	}, nil
}

func (s *Service) ListMessages(ctx context.Context, actor domain.Actor, in ListMessagesInput) (MessagePage, error) {
	thread, part, err := s.loadAuthorizedThread(ctx, actor, in.ThreadID, false)
	if err != nil {
		return MessagePage{}, err
	}
	readsFrom := int64(0)
	if part != nil {
		readsFrom = part.ReadsFrom
	}
	limit := domain.ClampPageLimit(in.Limit)
	msgs, total, err := s.stores.MessageReads.ListMessages(ctx, domain.MessageFilter{
		ThreadID:      thread.ID,
		ReadsFrom:     readsFrom,
		IncludeHidden: in.IncludeHidden,
		Limit:         limit + 1,
		AfterID:       in.AfterID,
		BeforeID:      in.BeforeID,
	})
	if err != nil {
		return MessagePage{}, err
	}
	msgs, hasMore := trimMessagePage(msgs, limit, in.BeforeID)
	if err := s.enrichMessages(ctx, msgs); err != nil {
		return MessagePage{}, err
	}
	receivedUpto, err := s.recordListMessagesReceipt(ctx, actor, thread, part, msgs)
	if err != nil {
		return MessagePage{}, err
	}
	return MessagePage{
		Items:        msgs,
		Total:        total,
		HasMore:      hasMore,
		NextCursor:   listMessagesNextCursor(msgs, hasMore, in.BeforeID),
		ReadsFrom:    readsFrom,
		ReceivedUpto: receivedUpto,
	}, nil
}

func trimMessagePage(msgs []domain.Message, limit int, beforeID int64) ([]domain.Message, bool) {
	if len(msgs) <= limit {
		return msgs, false
	}
	if beforeID > 0 {
		return msgs[len(msgs)-limit:], true
	}
	return msgs[:limit], true
}

func listMessagesNextCursor(msgs []domain.Message, hasMore bool, beforeID int64) string {
	if !hasMore || len(msgs) == 0 {
		return ""
	}
	if beforeID > 0 {
		return fmt.Sprintf("%d", msgs[0].ID)
	}
	return fmt.Sprintf("%d", msgs[len(msgs)-1].ID)
}

// recordListMessagesReceipt upserts the caller's poll receipt and publishes
// the receipt event, unless the session was push-delivered.
func (s *Service) recordListMessagesReceipt(ctx context.Context, actor domain.Actor, thread domain.Thread, part *domain.ThreadParticipant, msgs []domain.Message) (int64, error) {
	if len(msgs) == 0 || actor.Kind != domain.ActorSession || actor.SessionID <= 0 || part == nil {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	live, lErr := s.sessionLiveness(ctx, actor.SessionID)
	if lErr == nil && live.IsPushDelivered(now) {
		return 0, nil
	}
	receivedUpto := msgs[len(msgs)-1].ID
	var reqIDs []int64
	for _, m := range msgs {
		if m.Kind == domain.MessageKindRequest {
			reqIDs = append(reqIDs, m.ID)
		}
	}
	if err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.Receipts.UpsertThreadReceipt(txCtx, domain.ThreadReceipt{
			SessionID:    actor.SessionID,
			ThreadID:     thread.ID,
			ReceivedUpto: receivedUpto,
			ReceivedAt:   now,
			Mode:         "poll",
		}); err != nil {
			return err
		}
		if len(reqIDs) > 0 {
			if err := s.stores.MessageDelivery.MarkRequestStatusesReceived(txCtx, actor.AgentID, actor.SessionID, reqIDs, "poll", now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if s.bus != nil {
		// The payload holds integers only: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LiveReceiptUpdated{
			ThreadID: thread.ID, SessionID: &actor.SessionID, ReceivedUpto: &receivedUpto,
		}, "", now)
		if thread.OwnerUserID != nil && *thread.OwnerUserID > 0 {
			ch := fmt.Sprintf("user_%d", *thread.OwnerUserID)
			ev.Channel = ch
			_ = s.bus.Publish(ctx, ch, ev)
		}
		if thread.PublishesToTeamChannel() {
			ch := fmt.Sprintf("team_%d", *thread.TeamID)
			ev.Channel = ch
			_ = s.bus.Publish(ctx, ch, ev)
		}
	}
	return receivedUpto, nil
}

func (s *Service) ListThreadRequests(ctx context.Context, actor domain.Actor, threadID int64, state string, limit int, afterID, beforeID int64) (MessagePage, error) {
	thread, part, err := s.loadAuthorizedThread(ctx, actor, threadID, false)
	if err != nil {
		return MessagePage{}, err
	}
	readsFrom := int64(0)
	if part != nil {
		readsFrom = part.ReadsFrom
	}
	limit = domain.ClampPageLimit(limit)
	msgs, total, err := s.stores.MessageReads.ListThreadRequests(ctx, thread.ID, readsFrom, state, limit+1, afterID, beforeID)
	if err != nil {
		return MessagePage{}, err
	}
	hasMore := len(msgs) > limit
	if hasMore {
		if beforeID > 0 {
			msgs = msgs[len(msgs)-limit:]
		} else {
			msgs = msgs[:limit]
		}
	}
	if err := s.enrichMessages(ctx, msgs); err != nil {
		return MessagePage{}, err
	}
	var nextCursor string
	if hasMore && len(msgs) > 0 {
		if beforeID > 0 {
			nextCursor = fmt.Sprintf("%d", msgs[0].ID)
		} else {
			nextCursor = fmt.Sprintf("%d", msgs[len(msgs)-1].ID)
		}
	}
	return MessagePage{
		Items:      msgs,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
		ReadsFrom:  readsFrom,
	}, nil
}

type MyRequestPage struct {
	Items      []domain.MyRequestItem
	Total      int
	HasMore    bool
	NextCursor string
	AgentID    int64
	SessionID  *int64
}

// ListMyRequests lists request messages targeting the caller's session or whole agent
// across all threads within their scope, filtered by state ("open" or "all").
func (s *Service) ListMyRequests(ctx context.Context, actor domain.Actor, state string, limit int, afterID, beforeID int64) (MyRequestPage, error) {
	if !actor.IsAuthenticated() {
		return MyRequestPage{}, domain.ErrUnauthorized
	}
	state = strings.TrimSpace(state)
	if state == "" {
		state = "open"
	}
	if state != "open" && state != "all" {
		return MyRequestPage{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid request state filter.",
			"Use state=open or state=all.",
			apiv3.FieldProblem{Name: "state", Problem: "must be open or all"},
		)
	}

	id, err := s.resolveActorIdentity(ctx, actor, s.clock.Now().UTC())
	if err != nil {
		return MyRequestPage{}, err
	}

	var teamIDs []int64
	if actor.UserID > 0 {
		teamIDs, err = s.stores.TeamMembership.ListUserTeamIDs(ctx, actor.UserID)
		if err != nil {
			return MyRequestPage{}, err
		}
	}

	limit = domain.ClampPageLimit(limit)
	items, total, err := s.stores.MessageReads.ListMyRequests(ctx, domain.MyRequestFilter{
		AgentID:     id.agentID,
		SessionID:   id.sessionID,
		OwnerUserID: actor.UserID,
		TeamIDs:     teamIDs,
		State:       state,
		Limit:       limit + 1,
		AfterID:     afterID,
		BeforeID:    beforeID,
	})
	if err != nil {
		return MyRequestPage{}, err
	}

	hasMore := len(items) > limit
	if hasMore {
		if beforeID > 0 {
			items = items[len(items)-limit:]
		} else {
			items = items[:limit]
		}
	}

	if len(items) > 0 {
		msgs := make([]domain.Message, len(items))
		for i := range items {
			msgs[i] = items[i].Message
		}
		if err := s.enrichMessages(ctx, msgs); err != nil {
			return MyRequestPage{}, err
		}
		for i := range items {
			items[i].Message = msgs[i]
		}
	}

	var nextCursor string
	if hasMore && len(items) > 0 {
		if beforeID > 0 {
			nextCursor = fmt.Sprintf("%d", items[0].Message.ID)
		} else {
			nextCursor = fmt.Sprintf("%d", items[len(items)-1].Message.ID)
		}
	}

	return MyRequestPage{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
		AgentID:    id.agentID,
		SessionID:  id.sessionID,
	}, nil
}

func (s *Service) UpdateRequestStatus(ctx context.Context, actor domain.Actor, in UpdateRequestStatusInput) (UpdateRequestStatusResult, error) {
	if !actor.IsAuthenticated() {
		return UpdateRequestStatusResult{}, domain.ErrUnauthorized
	}
	now := s.clock.Now().UTC()
	thread, updated, allStatuses, notifyMach, notifyUsers, err := s.updateRequestStatusInTx(ctx, actor, in, now)
	if err != nil {
		return UpdateRequestStatusResult{}, err
	}
	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveRequestStatusChanged{
		ThreadID: thread.ID, RequestID: in.MessageID, State: string(updated.State()),
	}, now)
	return UpdateRequestStatusResult{
		ThreadID:  thread.ID,
		RequestID: in.MessageID,
		Status:    updated,
		All:       allStatuses,
	}, nil
}

// updateRequestStatusInTx transitions a request status in one transaction.
func (s *Service) updateRequestStatusInTx(ctx context.Context, actor domain.Actor, in UpdateRequestStatusInput, now time.Time) (domain.Thread, domain.RequestStatus, []domain.RequestStatus, []int64, []int64, error) {
	var (
		thread      domain.Thread
		updated     domain.RequestStatus
		allStatuses []domain.RequestStatus
		notifyMach  []int64
		notifyUsers []int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		msg, th, _, current, err := s.loadRequestStatusForUpdate(txCtx, actor, in, now)
		if err != nil {
			return err
		}
		targetState, cleanResult, ref := domain.ValidateRequestTransition(current, in.State, in.Result, in.ETAMinutes)
		if ref != nil {
			return ref
		}
		var (
			doneAt    *time.Time
			resultPtr *string
		)
		startedAt := &now
		if targetState == domain.RequestStateDone {
			doneAt = &now
			resultPtr = &cleanResult
		}
		upd, err := s.stores.Requests.UpdateRequestStatus(txCtx, current.ID, startedAt, in.ETAMinutes, doneAt, resultPtr)
		if err != nil {
			return err
		}
		upd.AgentName = current.AgentName
		upd.MachineName = current.MachineName
		upd.SessionCode = current.SessionCode
		byMsg, err := s.stores.Requests.ListRequestStatusesByMessages(txCtx, []int64{msg.ID})
		if err != nil {
			return err
		}
		parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		thread = th
		updated = upd
		allStatuses = byMsg[msg.ID]
		notifyMach, notifyUsers = collectAudience(th, parts)
		return nil
	})
	if err != nil {
		return domain.Thread{}, domain.RequestStatus{}, nil, nil, nil, err
	}
	return thread, updated, allStatuses, notifyMach, notifyUsers, nil
}

// loadRequestStatusForUpdate loads the request message, thread, identity and
// the caller's current request status.
func (s *Service) loadRequestStatusForUpdate(txCtx context.Context, actor domain.Actor, in UpdateRequestStatusInput, now time.Time) (domain.Message, domain.Thread, resolvedActorIdentity, domain.RequestStatus, error) {
	msg, err := s.stores.MessageReads.GetMessage(txCtx, in.MessageID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Request %d was not found.", in.MessageID),
				"Verify the request message ID and retry.",
			)
		}
		return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, err
	}
	if msg.Kind != domain.MessageKindRequest {
		return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Message %d is not a request.", in.MessageID),
			"Provide the ID of a request message.",
		)
	}
	th, _, err := s.loadAuthorizedThread(txCtx, actor, msg.ThreadID, true)
	if err != nil {
		return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, err
	}
	ident, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, err
	}
	current, err := s.stores.Requests.GetRequestStatusForActor(txCtx, msg.ID, ident.agentID, ident.sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, domain.Forbidden(
				apiv3.CodeAccessDenied,
				"You are not a recipient of this request.",
				"Only designated recipients can update the status of a request.",
			)
		}
		return domain.Message{}, domain.Thread{}, resolvedActorIdentity{}, domain.RequestStatus{}, err
	}
	return msg, th, ident, current, nil
}
