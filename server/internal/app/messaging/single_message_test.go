package messaging

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type singleMessageStubReads struct {
	messagingports.MessageReadRepository
	messages map[int64]domain.Message
	err      error
}

func (r singleMessageStubReads) GetMessage(_ context.Context, messageID int64) (domain.Message, error) {
	if r.err != nil {
		return domain.Message{}, r.err
	}
	m, ok := r.messages[messageID]
	if !ok {
		return domain.Message{}, domain.ErrNotFound
	}
	return m, nil
}

func (r singleMessageStubReads) ListMessageFiles(_ context.Context, _ []int64) (map[int64][]domain.MessageFile, error) {
	return map[int64][]domain.MessageFile{}, nil
}

type singleMessageStubReactions struct {
	messagingports.ReactionRepository
}

func (singleMessageStubReactions) ListReactionsByMessages(_ context.Context, _ []int64) (map[int64][]domain.Reaction, error) {
	return map[int64][]domain.Reaction{}, nil
}

type singleMessageStubRequests struct {
	messagingports.RequestRepository
}

func (singleMessageStubRequests) ListRequestStatusesByMessages(_ context.Context, _ []int64) (map[int64][]domain.RequestStatus, error) {
	return map[int64][]domain.RequestStatus{}, nil
}

func TestGetSingleMessageAuthAntiOracleAndHidden(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ownerOne := int64(1)
	ownerTwo := int64(2)
	hiddenAt := now.Add(-time.Minute)

	threads := &readAccessThreads{
		threads: map[int64]domain.Thread{
			10: {ID: 10, Subject: "Shared", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerOne},
			11: {ID: 11, Subject: "Open", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, Access: domain.ThreadAccessFree, OwnerUserID: &ownerOne},
			99: {ID: 99, Subject: "Other user", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerTwo},
		},
	}
	parts := readAccessParticipants{
		parts: map[int64]domain.ThreadParticipant{
			10: {ThreadID: 10, AgentID: 7, ReadsFrom: 100},
		},
	}
	reads := &singleMessageStubReads{
		messages: map[int64]domain.Message{
			50:  {ID: 50, ThreadID: 10, Kind: domain.MessageKindMessage, Content: "before reads_from"},
			100: {ID: 100, ThreadID: 10, Kind: domain.MessageKindMessage, Content: "visible", Summary: "sum"},
			101: {ID: 101, ThreadID: 10, Kind: domain.MessageKindMessage, Content: "secret hidden", Summary: "hidden sum", ArchivedAt: &hiddenAt},
			200: {ID: 200, ThreadID: 11, Kind: domain.MessageKindMessage, Content: "unjoined open"},
			300: {ID: 300, ThreadID: 99, Kind: domain.MessageKindMessage, Content: "other user"},
		},
	}

	svc := NewService(nil, Stores{
		ThreadQueries:    threads,
		ParticipantReads: parts,
		ThreadGrants:     readAccessGrants{},
		Availability:     readAccessAvailability{},
		TeamMembership:   readAccessTeams{},
		MessageReads:     reads,
		Reactions:        singleMessageStubReactions{},
		Requests:         singleMessageStubRequests{},
	}, nil, nil, clk)

	sess := domain.Actor{Kind: domain.ActorSession, UserID: ownerOne, AgentID: 7, SessionID: 70}
	op := domain.Actor{Kind: domain.ActorOperator, UserID: ownerOne}

	if _, err := svc.GetSingleMessage(context.Background(), domain.Actor{}, 100, false); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("anonymous err = %v, want ErrUnauthorized", err)
	}
	var ref *domain.Refusal
	if _, err := svc.GetSingleMessage(context.Background(), domain.Actor{Kind: domain.ActorMachine, UserID: ownerOne}, 100, false); !errors.As(err, &ref) || ref.Status != http.StatusForbidden || ref.Code != apiv3.CodeSessionRequired {
		t.Fatalf("machine err = %v, want 403 session_required", err)
	}
	if _, err := svc.GetSingleMessage(context.Background(), domain.Actor{Kind: domain.ActorGateway, UserID: ownerOne}, 100, false); !errors.As(err, &ref) || ref.Status != http.StatusForbidden || ref.Code != apiv3.CodeOutOfScope {
		t.Fatalf("gateway err = %v, want 403 out_of_scope", err)
	}

	for _, tc := range []struct {
		name  string
		actor domain.Actor
		msgID int64
	}{
		{"missing", sess, 999},
		{"before_reads_from", sess, 50},
		{"unjoined_open", sess, 200},
		{"other_user_session", sess, 300},
		{"other_user_operator", op, 300},
	} {
		_, err := svc.GetSingleMessage(context.Background(), tc.actor, tc.msgID, false)
		if !errors.As(err, &ref) || ref.Status != http.StatusNotFound || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("%s: err = %v, want 404 not_found", tc.name, err)
		}
	}

	got, err := svc.GetSingleMessage(context.Background(), sess, 100, false)
	if err != nil {
		t.Fatalf("visible message failed: %v", err)
	}
	if got.Message.Content != "visible" || got.Thread.Subject != "Shared" {
		t.Fatalf("unexpected result: %+v", got)
	}

	hiddenMasked, err := svc.GetSingleMessage(context.Background(), sess, 101, false)
	if err != nil {
		t.Fatalf("hidden message failed: %v", err)
	}
	if hiddenMasked.Message.Content != "" || hiddenMasked.Message.Summary != "" {
		t.Fatalf("expected masked hidden content/summary, got %q / %q", hiddenMasked.Message.Content, hiddenMasked.Message.Summary)
	}
	hiddenShown, err := svc.GetSingleMessage(context.Background(), sess, 101, true)
	if err != nil {
		t.Fatalf("hidden=1 message failed: %v", err)
	}
	if hiddenShown.Message.Content != "secret hidden" || hiddenShown.Message.Summary != "hidden sum" {
		t.Fatalf("expected unmasked hidden content/summary, got %q / %q", hiddenShown.Message.Content, hiddenShown.Message.Summary)
	}

	reads.err = errors.New("db down")
	if _, err := svc.GetSingleMessage(context.Background(), sess, 100, false); err == nil || errors.As(err, &ref) {
		t.Fatalf("expected raw DB error, got %v", err)
	}
}
