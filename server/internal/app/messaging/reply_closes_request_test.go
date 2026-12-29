package messaging

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type captureEventBus struct {
	events []ports.Event
}

func (b *captureEventBus) Publish(_ context.Context, _ string, event ports.Event) error {
	b.events = append(b.events, event)
	return nil
}

func (b *captureEventBus) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

type stubReplyOpenRepo struct {
	*stubLifecycleLeaveRepo
	messagingports.MessageReadRepository
	messagingports.MessageDeliveryRepository
	messagingports.ReceiptRepository

	messages       map[int64]domain.Message
	openReqs       map[int64]domain.RequestStatus
	defaultReplyTo *int64
}

func (r *stubReplyOpenRepo) GetMessage(_ context.Context, id int64) (domain.Message, error) {
	m, ok := r.messages[id]
	if !ok {
		return domain.Message{}, domain.ErrNotFound
	}
	return m, nil
}

func (r *stubReplyOpenRepo) GetThreadReceiptUpto(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (r *stubReplyOpenRepo) GetDefaultReplyTo(context.Context, int64, int64, int64, int64) (*int64, error) {
	if r.defaultReplyTo == nil {
		return nil, domain.ErrNotFound
	}
	id := *r.defaultReplyTo
	return &id, nil
}

func (r *stubReplyOpenRepo) ListUnreceivedMessages(context.Context, int64, int64, time.Time, int64, int64, int64, int) ([]domain.UnreceivedMessage, int, error) {
	return nil, 0, nil
}

func (r *stubReplyOpenRepo) ListRecentMessagesForConduct(context.Context, int64, int) ([]domain.ConductRecentMessage, error) {
	return nil, nil
}

func (r *stubReplyOpenRepo) ComputeRecipientsStatus(context.Context, []domain.RecipientTarget, time.Time) ([]domain.RecipientStatus, error) {
	return nil, nil
}

func (r *stubReplyOpenRepo) GetSessionLiveness(context.Context, int64) (domain.SessionLiveness, error) {
	return domain.SessionLiveness{}, domain.ErrNotFound
}

func (r *stubReplyOpenRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return domain.User{ID: caseOwner, Login: "owner"}, nil
}

func (r *stubReplyOpenRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (r *stubReplyOpenRepo) EnsureHumanAgent(context.Context, domain.User, time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 90, AgentType: domain.AgentTypeHuman}, nil
}

func (r *stubReplyOpenRepo) AutoCloseReplyRequest(_ context.Context, replyToMessageID, agentID, sessionID int64, result string, now time.Time) (domain.RequestStatus, bool, error) {
	status, ok := r.openReqs[replyToMessageID]
	if !ok || status.DoneAt != nil || status.ClosedAt != nil || status.AgentID != agentID {
		return domain.RequestStatus{}, false, nil
	}
	if status.SessionID != nil && *status.SessionID != sessionID {
		return domain.RequestStatus{}, false, nil
	}
	status.DoneAt = &now
	status.Result = result
	r.openReqs[replyToMessageID] = status
	return status, true, nil
}

func (r *stubReplyOpenRepo) ListOpenThreadRequestIDsForActor(_ context.Context, _ int64, agentID int64, sessionID *int64) ([]int64, error) {
	var ids []int64
	for msgID, status := range r.openReqs {
		if status.AgentID != agentID || status.DoneAt != nil || status.ClosedAt != nil {
			continue
		}
		if status.SessionID != nil && (sessionID == nil || *status.SessionID != *sessionID) {
			continue
		}
		ids = append(ids, msgID)
	}
	slices.Sort(ids)
	return ids, nil
}

func newReplyOpenTestService(openIDs []int64, defaultReplyTo *int64) (*Service, *stubReplyOpenRepo, *captureEventBus) {
	owner := caseOwner
	session := caseSession
	messages := make(map[int64]domain.Message, len(openIDs))
	openReqs := make(map[int64]domain.RequestStatus, len(openIDs))
	for _, id := range openIDs {
		messages[id] = domain.Message{ID: id, ThreadID: caseThread, Kind: domain.MessageKindRequest}
		openReqs[id] = domain.RequestStatus{ID: id * 10, MessageID: id, AgentID: caseAgent.AgentID, SessionID: &session}
	}
	repo := &stubReplyOpenRepo{
		stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
			thread: domain.Thread{ID: caseThread, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, CreatedBy: 11, Access: domain.ThreadAccessFree},
			participants: []domain.ThreadParticipant{
				{ID: 1, ThreadID: caseThread, AgentID: caseAgent.AgentID, SessionID: &session, Role: string(domain.ParticipantRoleCreator), OwnerUserID: owner, AgentType: "gemini"},
				{ID: 2, ThreadID: caseThread, AgentID: 90, Role: string(domain.ParticipantRoleMember), OwnerUserID: owner, AgentType: domain.AgentTypeHuman},
			},
		},
		messages:       messages,
		openReqs:       openReqs,
		defaultReplyTo: defaultReplyTo,
	}
	bus := &captureEventBus{}
	svc := NewService(stubInlineTx{}, Stores{
		ThreadQueries: repo, ThreadWrites: repo, ParticipantReads: repo, ParticipantWrites: repo,
		MessageReads: repo, MessageWrites: repo, Requests: repo, OpenRequests: repo,
		Receipts: repo, MessageDelivery: repo, Conduct: repo, AgentIdentity: repo,
	}, repo, bus, stubFixedClock{now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)})
	svc.conduct = domain.DefaultConductConfig()
	return svc, repo, bus
}

func TestPostMessageAutoClosesExplicitReplyAndRemindsOpenRequests(t *testing.T) {
	ctx := context.Background()
	req1 := int64(501)
	req2 := int64(502)
	svc, repo, bus := newReplyOpenTestService([]int64{req1, req2}, &req1)

	msg1, err := svc.PostMessage(ctx, caseAgent, PostMessageInput{
		ThreadID: caseThread,
		Content:  "Working on something else.",
	})
	if err != nil {
		t.Fatalf("auto-defaulted PostMessage: %v", err)
	}
	if !msg1.ReplyToDefaulted {
		t.Fatal("expected ReplyToDefaulted = true")
	}
	if repo.openReqs[req1].DoneAt != nil {
		t.Fatal("auto-defaulted reply_to must not auto-close request")
	}
	if len(msg1.Reminders) != 1 || msg1.Reminders[0].Rule != domain.ConductRuleOpenRequests {
		t.Fatalf("expected single open_requests reminder, got %+v", msg1.Reminders)
	}
	if !strings.Contains(msg1.Reminders[0].Line, "#501") || !strings.Contains(msg1.Reminders[0].Line, "#502") {
		t.Fatalf("reminder line should list #501 and #502, got %q", msg1.Reminders[0].Line)
	}

	bus.events = nil
	msg2, err := svc.PostMessage(ctx, caseAgent, PostMessageInput{
		ThreadID:   caseThread,
		Content:    strings.Repeat("a", 1600),
		ReplyTo:    &req1,
		ReplyToSet: true,
	})
	if err != nil {
		t.Fatalf("explicit reply PostMessage: %v", err)
	}
	if repo.openReqs[req1].DoneAt == nil {
		t.Fatal("explicit reply_to must auto-close req1")
	}
	if repo.openReqs[req2].DoneAt != nil {
		t.Fatal("req2 must remain open")
	}
	if len(msg2.Reminders) != 2 || msg2.Reminders[0].Rule != domain.ConductRuleTooLong || msg2.Reminders[1].Rule != domain.ConductRuleOpenRequests {
		t.Fatalf("expected [too_long, open_requests] reminders, got %+v", msg2.Reminders)
	}
	if strings.Contains(msg2.Reminders[1].Line, "#501") || !strings.Contains(msg2.Reminders[1].Line, "#502") {
		t.Fatalf("open_requests reminder after closing 501 should list only #502, got %q", msg2.Reminders[1].Line)
	}
	sawStatusChanged := false
	for _, event := range bus.events {
		if event.Type == string(domain.LiveTypeRequestStatusChanged) {
			sawStatusChanged = true
		}
	}
	if !sawStatusChanged {
		t.Fatal("expected LiveRequestStatusChanged event on bus")
	}

	msg3, err := svc.PostMessage(ctx, caseHuman, PostMessageInput{
		ThreadID:   caseThread,
		Content:    "Human note.",
		ReplyTo:    &req2,
		ReplyToSet: true,
	})
	if err != nil {
		t.Fatalf("human PostMessage: %v", err)
	}
	if repo.openReqs[req2].DoneAt != nil {
		t.Fatal("human reply must not auto-close agent request")
	}
	if len(msg3.Reminders) != 0 {
		t.Fatalf("human post must not emit open_requests reminder, got %+v", msg3.Reminders)
	}

	msg4, err := svc.PostMessage(ctx, caseAgent, PostMessageInput{
		ThreadID:   caseThread,
		Content:    "Done with req2.",
		ReplyTo:    &req2,
		ReplyToSet: true,
	})
	if err != nil {
		t.Fatalf("explicit reply to req2: %v", err)
	}
	if repo.openReqs[req2].DoneAt == nil || repo.openReqs[req2].Result != "Done with req2." {
		t.Fatalf("req2 status = %+v, want done with result", repo.openReqs[req2])
	}
	if len(msg4.Reminders) != 0 {
		t.Fatalf("expected no reminders once all open requests are closed, got %+v", msg4.Reminders)
	}
}
