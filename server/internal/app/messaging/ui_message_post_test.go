package messaging

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
)

type stubUIMessagePostRepo struct {
	docExists  bool
	msgExists  bool
	partAgent  int64
	partSess   *int64
	partErr    error
	sessAgent  int64
	sessID     int64
	sessErr    error
	agentID    int64
	agentErr   error
	displayErr error
	display    string
}

func (s *stubUIMessagePostRepo) DocumentInThreadExists(context.Context, int64, int64) (bool, error) {
	return s.docExists, nil
}
func (s *stubUIMessagePostRepo) MessageInThreadExists(context.Context, int64, int64) (bool, error) {
	return s.msgExists, nil
}
func (s *stubUIMessagePostRepo) FindThreadParticipantByAgent(context.Context, int64, int64) (int64, *int64, error) {
	return s.partAgent, s.partSess, s.partErr
}
func (s *stubUIMessagePostRepo) FindThreadParticipantByAvailability(context.Context, int64, int64, int64) (int64, *int64, error) {
	return s.partAgent, s.partSess, s.partErr
}
func (s *stubUIMessagePostRepo) FindSessionRecipient(context.Context, string, bool, int64) (int64, int64, error) {
	return s.sessAgent, s.sessID, s.sessErr
}
func (s *stubUIMessagePostRepo) FindAgentRecipient(context.Context, string, string, bool, int64) (int64, error) {
	return s.agentID, s.agentErr
}
func (s *stubUIMessagePostRepo) GetUserDisplayName(context.Context, int64) (string, error) {
	return s.display, s.displayErr
}

func newUIMessagePostTestService(repo *stubUIMessagePostRepo) *Service {
	return NewService(nil, Stores{UIPostRecipient: repo, UIPostContext: repo}, nil, nil, nil)
}

func TestUIMessagePostParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 3}

	t.Run("reference checks reject missing doc or reply_to", func(t *testing.T) {
		docID := int64(11)
		replyID := int64(22)
		svc := newUIMessagePostTestService(&stubUIMessagePostRepo{docExists: false, msgExists: true})
		if err := svc.CheckUIPostReferences(ctx, 5, &docID, nil); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing doc err = %v, want ErrNotFound", err)
		}
		svc = newUIMessagePostTestService(&stubUIMessagePostRepo{docExists: true, msgExists: false})
		if err := svc.CheckUIPostReferences(ctx, 5, &docID, &replyID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing reply err = %v, want ErrNotFound", err)
		}
	})

	t.Run("recipient resolution handles session, agent, and unknown", func(t *testing.T) {
		svc := newUIMessagePostTestService(&stubUIMessagePostRepo{sessAgent: 8, sessID: 99, agentErr: domain.ErrNotFound})
		ag, sess, err := svc.ResolveUIPostRecipient(ctx, actor, 5, nil, "a@m#abcde")
		if err != nil || ag == nil || *ag != 8 || sess == nil || *sess != 99 {
			t.Fatalf("session recipient = (%v, %v, %v)", ag, sess, err)
		}
		if _, _, err := svc.ResolveUIPostRecipient(ctx, actor, 5, nil, "a@m"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing agent err = %v, want ErrNotFound", err)
		}
	})

	t.Run("user display name trims and falls back cleanly", func(t *testing.T) {
		svc := newUIMessagePostTestService(&stubUIMessagePostRepo{display: "  Louis  "})
		if got := svc.LookupUserDisplayName(ctx, 3); got != "Louis" {
			t.Fatalf("LookupUserDisplayName = %q, want Louis", got)
		}
		if got := svc.LookupUserDisplayName(ctx, 0); got != "" {
			t.Fatalf("LookupUserDisplayName(0) = %q, want empty", got)
		}
	})
}
