package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type detachOrderStub struct {
	contentports.DeckThreadPolicyRepository
	contentports.DeckThreadLinkRepository
}

func (detachOrderStub) GetThreadDeckPolicy(_ context.Context, id int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	owner := id - 8 // thread 9 belongs to user 1, thread 10 to user 2
	return domain.ThreadDeckPolicy{ID: id, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}, nil
}

func (detachOrderStub) GetDeckThreadLink(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{}, domain.ErrNotFound
}

func (detachOrderStub) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func TestDetachChecksReachFirst(t *testing.T) {
	t.Parallel()
	svc := NewService(nil, Stores{
		Threads:            outsideThreadStub{},
		DeckThreadPolicies: detachOrderStub{},
		DeckThreadLinks:    detachOrderStub{},
	}, nil, nil, domain.SecretKeyRing{})
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	for threadID, why := range map[int64]string{
		9:  "Document is not attached to this thread.",
		10: "Thread not found.",
	} {
		_, err := svc.detachDeckInTx(context.Background(), actor, threadID, 3, time.Time{})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Why != why {
			t.Errorf("thread %d: got %v, want %q", threadID, err, why)
		}
	}
}
