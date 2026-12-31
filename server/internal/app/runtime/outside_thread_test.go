package runtime

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDeliveryOutsideThread(t *testing.T) {
	t.Parallel()
	owner, other := int64(1), int64(2)
	threads := map[int64]domain.Thread{}
	for i, state := range []string{domain.ThreadStateOpen, domain.ThreadStateClosed, domain.ThreadStateArchived} {
		threads[int64(10+i)] = domain.Thread{ID: int64(10 + i), State: state, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}
		threads[int64(20+i)] = domain.Thread{ID: int64(20 + i), State: state, Scope: domain.ThreadScopePersonal, OwnerUserID: &other}
	}
	msgs := &stubThreads{threads: threads}
	msgSvc := messagingOn(msgs)
	svc := NewService(stubTxManager{}, Stores{}, nil, msgSvc, nil, &stubClock{now: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}, quietNeighbours{}, quietNeighbours{})
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 6, SessionID: 60}
	sess := domain.SessionDetail{Session: domain.Session{ID: 60, AgentID: 6}}
	for id := range threads {
		_, err := svc.loadWritableDeliveryThread(context.Background(), actor, sess, id)
		if id < 20 {
			assertRefusal(t, err, 403, apiv3.CodeNotParticipant)
		} else {
			assertRefusal(t, err, 404, apiv3.CodeNotFound)
		}
	}
}

func TestAnnounceOutsideThread(t *testing.T) {
	t.Parallel()
	owner, other := int64(1), int64(2)
	svc := NewService(stubTxManager{}, Stores{}, nil, messagingOn(&stubThreads{}), nil, &stubClock{}, quietNeighbours{}, quietNeighbours{})
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1}
	sess := domain.SessionDetail{Session: domain.Session{ID: 60, AgentID: 6}}
	for ownerID, want := range map[*int64]struct {
		status int
		code   apiv3.RefusalCode
	}{&owner: {403, apiv3.CodeNotParticipant}, &other: {404, apiv3.CodeNotFound}} {
		th := domain.Thread{ID: 10, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: ownerID}
		assertRefusal(t, svc.announceSessionParticipates(context.Background(), machine, sess, th, 501), want.status, want.code)
	}
}
