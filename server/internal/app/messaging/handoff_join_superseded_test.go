package messaging

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestJoinThreadSuppressesArrivalWhenHandoffSuccessorIsPresent(t *testing.T) {
	owner := int64(1)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	endedAt := now.Add(-time.Minute)
	succID := int64(20)
	relayID := int64(30)
	peerID := int64(99)

	t.Run("live successor already in thread skips enrollment and arrival line", func(t *testing.T) {
		repo := newStubEntryReceiptRepo(domain.Thread{
			ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 1,
		})
		repo.participants = []domain.ThreadParticipant{
			{ID: 1, ThreadID: 100, AgentID: 1, SessionID: &succID, Role: "creator"},
			{ID: 2, ThreadID: 100, AgentID: 2, SessionID: &peerID, Role: "member"},
		}
		repo.successors[10] = domain.SessionDetail{Session: domain.Session{ID: succID, AgentID: 1}}
		rule := &entryRule{isForeseen: true}
		svc := newEntryReceiptTestService(repo, now)
		svc.SetGestureObserver(rule)
		oldSession := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 1, SessionID: 10, AgentName: "dev", MachineName: "box"}

		res, err := svc.JoinThread(t.Context(), oldSession, 100, "catching up")
		if err != nil {
			t.Fatalf("JoinThread: %v", err)
		}
		if res.Added || res.Participant.ID != 1 {
			t.Fatalf("res = %+v, want Added=false and successor participant ID 1", res)
		}
		if len(repo.participants) != 2 {
			t.Fatalf("participants = %+v, want old session not re-added", repo.participants)
		}
		if len(repo.messages) != 0 {
			t.Fatalf("messages = %+v, want no arrival line", repo.messages)
		}
		if len(rule.asked) != 0 {
			t.Fatalf("gesture observer asked %+v, want none", rule.asked)
		}
	})

	t.Run("hibernated successor in thread also suppresses arrival", func(t *testing.T) {
		repo := newStubEntryReceiptRepo(domain.Thread{
			ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 1,
		})
		repo.participants = []domain.ThreadParticipant{
			{ID: 3, ThreadID: 100, AgentID: 1, SessionID: &succID, Role: "member"},
		}
		repo.successors[10] = domain.SessionDetail{Session: domain.Session{ID: succID, AgentID: 1, EndedAt: &endedAt}, Hibernated: true}
		svc := newEntryReceiptTestService(repo, now)
		oldSession := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 1, SessionID: 10, AgentName: "dev", MachineName: "box"}

		res, err := svc.JoinThread(t.Context(), oldSession, 100, "late write")
		if err != nil || res.Added || len(repo.messages) != 0 || len(repo.participants) != 1 {
			t.Fatalf("got res=%+v err=%v msgs=%d parts=%d", res, err, len(repo.messages), len(repo.participants))
		}
	})

	t.Run("chained handoff relay in thread suppresses arrival", func(t *testing.T) {
		repo := newStubEntryReceiptRepo(domain.Thread{
			ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 1,
		})
		repo.participants = []domain.ThreadParticipant{
			{ID: 4, ThreadID: 100, AgentID: 1, SessionID: &relayID, Role: "member"},
		}
		repo.successors[10] = domain.SessionDetail{Session: domain.Session{ID: succID, AgentID: 1, EndedAt: &endedAt}}
		repo.successors[succID] = domain.SessionDetail{Session: domain.Session{ID: relayID, AgentID: 1}}
		svc := newEntryReceiptTestService(repo, now)
		oldSession := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 1, SessionID: 10, AgentName: "dev", MachineName: "box"}

		res, err := svc.JoinThread(t.Context(), oldSession, 100, "late write")
		if err != nil || res.Added || len(repo.messages) != 0 || len(repo.participants) != 1 {
			t.Fatalf("got res=%+v err=%v msgs=%d parts=%d", res, err, len(repo.messages), len(repo.participants))
		}
	})

	t.Run("successor absent from thread allows normal join", func(t *testing.T) {
		repo := newStubEntryReceiptRepo(domain.Thread{
			ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 2,
		})
		repo.participants = []domain.ThreadParticipant{
			{ID: 2, ThreadID: 100, AgentID: 2, SessionID: &peerID, Role: "creator"},
		}
		repo.successors[10] = domain.SessionDetail{Session: domain.Session{ID: succID, AgentID: 1}}
		svc := newEntryReceiptTestService(repo, now)
		oldSession := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 1, SessionID: 10, AgentName: "dev", MachineName: "box"}

		res, err := svc.JoinThread(t.Context(), oldSession, 100, "helping here")
		if err != nil || !res.Added || len(repo.messages) != 1 || len(repo.participants) != 2 {
			t.Fatalf("got res=%+v err=%v msgs=%d parts=%d, want normal join", res, err, len(repo.messages), len(repo.participants))
		}
	})
}
