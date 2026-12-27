package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// UIThreadPendingRequest groups unresolved recipients under one open request
// blocking an unconfirmed thread close.
type UIThreadPendingRequest struct {
	RequestID  int64
	Recipients []string
}

// AdminCloseThreadResult holds the outcome of an operator close attempt. When
// Pending is non-empty, no close was performed and the caller must surface a
// 409 pending_requests guardrail.
type AdminCloseThreadResult struct {
	ThreadID        int64
	Subject         string
	Goal            *string
	ClosedAt        time.Time
	Conclusion      *string
	SystemMessageID int64
	Pending         []UIThreadPendingRequest
}

type AdminReopenThreadResult struct {
	ThreadID        int64
	Subject         string
	Goal            *string
	ReopenedAt      time.Time
	SystemMessageID int64
}

type AdminRenameThreadResult struct {
	ThreadID        int64
	Subject         string
	Goal            *string
	State           string
	Renamed         bool
	SystemMessageID int64
}

func threadNotOperableErr(threadID int64) error {
	return domain.Forbidden(
		apiv3.CodeThreadNotOperable,
		fmt.Sprintf("Thread %d is not yours: closing, renaming, setting the goal or reopening is reserved to its owner (personal thread) or to the members of its team (team thread).", threadID),
		"Ask its owner or a member of its team.",
	).WithDetails(map[string]any{"thread_id": threadID})
}

func (s *Service) loadOperableUIThread(ctx context.Context, actor domain.Actor, threadID int64, action domain.ThreadActionKind) (uiports.UIAdminThreadMeta, error) {
	t, err := s.stores.ThreadAdmin.GetUIThreadForAdmin(ctx, actor.UserID, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIAdminThreadMeta{}, domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
		}
		return uiports.UIAdminThreadMeta{}, fmt.Errorf("load thread %d: %w", threadID, err)
	}
	isMember := false
	if t.Scope == domain.ThreadScopeTeam && t.TeamID != nil && *t.TeamID > 0 {
		isMember, err = s.stores.ThreadAdmin.IsUIThreadTeamOperable(ctx, *t.TeamID, actor.UserID)
		if err != nil {
			return uiports.UIAdminThreadMeta{}, fmt.Errorf("check team operability for thread %d: %w", t.ID, err)
		}
	}
	participantsOnly := t.Scope == domain.ThreadScopeTeam && t.TeamVisibility == "participants"
	if !domain.CanPerformThreadAction(action, domain.ThreadActionRelation{
		TeamThread:           t.Scope == domain.ThreadScopeTeam,
		Owner:                t.OwnerUserID != nil && *t.OwnerUserID == actor.UserID,
		TeamMember:           isMember,
		Participant:          participantsOnly,
		TeamParticipantsOnly: participantsOnly,
	}) {
		return uiports.UIAdminThreadMeta{}, threadNotOperableErr(t.ID)
	}
	return t, nil
}

func lostTransitionError(threadID int64, currentState string, notFound bool, target string) error {
	if notFound {
		return domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Thread %d was not found.", threadID),
			"Verify the thread ID and retry.",
		)
	}
	return domain.RefuseLostThreadTransition(currentState, target)
}

func groupPendingUIThreadRequests(rows []uiports.UIThreadPendingRecipientRow) []UIThreadPendingRequest {
	if len(rows) == 0 {
		return nil
	}
	order := make([]int64, 0)
	byReq := make(map[int64][]string)
	for _, row := range rows {
		if _, seen := byReq[row.RequestID]; !seen {
			order = append(order, row.RequestID)
		}
		rec := row.Handle
		if row.SessionCode != "" {
			rec += "#" + row.SessionCode
		}
		byReq[row.RequestID] = append(byReq[row.RequestID], rec)
	}
	out := make([]UIThreadPendingRequest, 0, len(order))
	for _, reqID := range order {
		out = append(out, UIThreadPendingRequest{
			RequestID:  reqID,
			Recipients: byReq[reqID],
		})
	}
	return out
}

// AdminCloseThread closes an open thread on behalf of a UI operator, enforcing
// operability and the pending-requests confirmation guardrail.
func (s *Service) AdminCloseThread(ctx context.Context, actor domain.Actor, threadID int64, conclusion string, confirm bool, resolveHumanAgent func(context.Context) (int64, error)) (AdminCloseThreadResult, error) {
	t, err := s.loadOperableUIThread(ctx, actor, threadID, domain.ThreadActionClose)
	if err != nil {
		return AdminCloseThreadResult{}, err
	}
	if t.State != "open" {
		return AdminCloseThreadResult{}, domain.Conflict(apiv3.CodeThreadClosed, "Thread is already closed or archived.", "Nothing to close.")
	}
	if !confirm {
		rows, err := s.stores.ThreadAdmin.ListUIThreadPendingRequests(ctx, threadID)
		if err != nil {
			return AdminCloseThreadResult{}, err
		}
		if pending := groupPendingUIThreadRequests(rows); len(pending) > 0 {
			return AdminCloseThreadResult{Pending: pending}, nil
		}
	}
	if resolveHumanAgent == nil {
		return AdminCloseThreadResult{}, fmt.Errorf("resolve human agent callback is required")
	}
	humanAgentID, err := resolveHumanAgent(ctx)
	if err != nil {
		return AdminCloseThreadResult{}, err
	}

	now := s.clock.Now().UTC()
	concl := strings.TrimSpace(conclusion)
	var conclPtr *string
	if concl != "" {
		conclPtr = &concl
	}
	sysText := "Thread closed by operator."
	if concl != "" {
		sysText = "Thread closed by operator: " + concl
	}
	_, evData, err := domain.EncodeEventFields(domain.ClosedEvent{
		Actor:      domain.EventActorOf(actor, actor.Handle()),
		Conclusion: concl,
	})
	if err != nil {
		return AdminCloseThreadResult{}, err
	}
	decisionText := concl
	if decisionText == "" {
		decisionText = "Thread closed by operator"
	}
	decisionText = domain.TruncateRunes(decisionText, 500)

	sysMsgID, lostState, notFound, err := s.stores.ThreadAdmin.CloseUIThreadTx(ctx, uiports.CloseUIThreadTxParams{
		Thread: t, ClosedByAgentID: humanAgentID, Conclusion: conclPtr,
		SystemContent: sysText, EventDataJSON: evData, DecisionText: decisionText, Now: now,
	})
	if err != nil {
		return AdminCloseThreadResult{}, err
	}
	if notFound || lostState != "" {
		return AdminCloseThreadResult{}, lostTransitionError(threadID, lostState, notFound, domain.ThreadStateClosed)
	}
	return AdminCloseThreadResult{
		ThreadID: threadID, Subject: t.Subject, Goal: t.Goal,
		ClosedAt: now, Conclusion: conclPtr, SystemMessageID: sysMsgID,
	}, nil
}

func (s *Service) AdminReopenThread(ctx context.Context, actor domain.Actor, threadID int64, rawReason string) (AdminReopenThreadResult, error) {
	t, err := s.loadOperableUIThread(ctx, actor, threadID, domain.ThreadActionReopen)
	if err != nil {
		return AdminReopenThreadResult{}, err
	}
	if t.State == "open" {
		return AdminReopenThreadResult{}, domain.Conflict(apiv3.CodeAlreadyOpen, "Thread is already open.", "Nothing to reopen.")
	}
	if t.State == "archived" {
		return AdminReopenThreadResult{}, domain.Conflict(apiv3.CodeThreadArchived, "Archived threads cannot be reopened.", "Open a new thread instead.")
	}

	now := s.clock.Now().UTC()
	reason := strings.TrimSpace(rawReason)
	sysText := "Thread reopened by operator."
	if reason != "" {
		sysText = "Thread reopened by operator: " + reason
	}
	_, evData, err := domain.EncodeEventFields(domain.ReopenedEvent{Actor: domain.EventActorOf(actor, actor.Handle()), Reason: reason})
	if err != nil {
		return AdminReopenThreadResult{}, err
	}

	sysMsgID, lostState, notFound, err := s.stores.ThreadAdmin.ReopenUIThreadTx(ctx, uiports.ReopenUIThreadTxParams{
		Thread: t, SystemContent: sysText, EventDataJSON: evData, Now: now,
	})
	if err != nil {
		return AdminReopenThreadResult{}, err
	}
	if notFound || lostState != "" {
		return AdminReopenThreadResult{}, lostTransitionError(threadID, lostState, notFound, domain.ThreadStateOpen)
	}
	return AdminReopenThreadResult{
		ThreadID: threadID, Subject: t.Subject, Goal: t.Goal,
		ReopenedAt: now, SystemMessageID: sysMsgID,
	}, nil
}

// AdminRenameThread validates the new subject and renames a non-archived thread
// on behalf of a UI operator.
func (s *Service) AdminRenameThread(ctx context.Context, actor domain.Actor, threadID int64, rawSubject string) (AdminRenameThreadResult, error) {
	subj := strings.TrimSpace(rawSubject)
	if n := utf8.RuneCountInString(subj); n < 3 || n > 200 || strings.ContainsAny(subj, "\r\n") {
		return AdminRenameThreadResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Thread subject must be a single line between 3 and 200 characters.",
			"Provide a valid subject.",
			apiv3.FieldProblem{Name: "subject", Problem: "must be 3..200 single-line characters"},
		)
	}
	t, err := s.loadOperableUIThread(ctx, actor, threadID, domain.ThreadActionRename)
	if err != nil {
		return AdminRenameThreadResult{}, err
	}
	if t.State == "archived" {
		return AdminRenameThreadResult{}, domain.Conflict(apiv3.CodeThreadArchived, "Archived threads cannot be renamed.", "Choose an active thread.")
	}
	if t.Subject == subj {
		return AdminRenameThreadResult{
			ThreadID: threadID, Subject: subj, Goal: t.Goal, State: t.State, Renamed: false,
		}, nil
	}

	now := s.clock.Now().UTC()
	_, evData, err := domain.EncodeEventFields(domain.RenamedEvent{
		Actor: domain.EventActorOf(actor, actor.Handle()),
		New:   subj,
		Old:   t.Subject,
	})
	if err != nil {
		return AdminRenameThreadResult{}, err
	}
	sysMsgID, err := s.stores.ThreadAdmin.RenameUIThread(ctx, uiports.RenameUIThreadParams{
		Thread: t, NewSubject: subj,
		SystemContent: fmt.Sprintf("Thread renamed to %q by operator.", subj),
		EventDataJSON: evData, Now: now,
	})
	if err != nil {
		return AdminRenameThreadResult{}, err
	}
	return AdminRenameThreadResult{
		ThreadID: threadID, Subject: subj, Goal: t.Goal,
		State: t.State, Renamed: true, SystemMessageID: sysMsgID,
	}, nil
}
