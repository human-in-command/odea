package runtime

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAnnounceTurnWaitAuthZ(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}

	owner := int64(1)
	msgRepo := &stubThreads{
		threads: map[int64]domain.Thread{
			77: {ID: 77, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner},
		},
		messages: map[int64]domain.Message{
			501: {ID: 501, ThreadID: 77},
		},
		participants: map[[3]int64]bool{
			{77, 20, 200}: true, // session 200 participates in thread 77
		},
	}
	msgSvc := messagingOn(msgRepo)
	sessRepo := stubSessions{
		200: {Session: domain.Session{ID: 200, AgentID: 20, Code: "m200a"}, AgentName: "member", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
		201: {Session: domain.Session{ID: 201, AgentID: 21, Code: "o201a"}, AgentName: "outsider", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
	}
	orchRepo := &stubWaitRepo{}
	svc := NewService(stubTxManager{}, waitStores(orchRepo), sessRepo, msgSvc, nil, clk, quietNeighbours{}, quietNeighbours{})

	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}

	// Non-participant session refused 403 not_participant.
	_, err := svc.AnnounceTurnWait(ctx, machActor, 201, []int64{501}, now)
	assertRefusal(t, err, 403, apiv3.CodeNotParticipant)

	// Participant session allowed.
	lineID, err := svc.AnnounceTurnWait(ctx, machActor, 200, []int64{501}, now)
	if err != nil || lineID <= 0 {
		t.Fatalf("AnnounceTurnWait for participant failed: lineID=%d err=%v", lineID, err)
	}
}
