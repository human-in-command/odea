package httpapi

import (
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"testing"
	"time"
)

func TestLotH1EnumFixes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	t.Run("uiOverviewSession.state uses SessionState including will_not_answer", func(t *testing.T) {
		var listening, busy, silent int
		b := &overviewSessionBuild{
			actor: domain.Actor{Kind: domain.ActorOperator, UserID: 1},
			now:   now,
			deliveryStates: map[int64]domain.DeliverySessionState{
				10: {Suspended: true},
			},
			listening: &listening,
			busy:      &busy,
			silent:    &silent,
		}
		deliverer := "connector"
		row := overviewSessRow{
			id:          10,
			code:        "s10",
			ownerUserID: 1,
			agentType:   "claude",
			deliverer:   &deliverer,
			heartbeatAt: &now,
			lastSeenAt:  now,
		}
		got := b.buildOverviewSessionEntry(row)
		if got.State != domain.SessionStateWillNotAnswer {
			t.Fatalf("uiOverviewSession.State = %q, want %q", got.State, domain.SessionStateWillNotAnswer)
		}
		if !got.State.Valid() {
			t.Fatalf("uiOverviewSession.State %q is not Valid()", got.State)
		}
	})

	t.Run("pendingInviteDecidedJSON.state uses PendingInviteState including approved_thread", func(t *testing.T) {
		got := pendingInviteDecidedToJSON(messagingapp.DecidePendingInviteResult{
			Invite: domain.PendingAgentInvite{
				ID:       40,
				ThreadID: 5,
				State:    domain.PendingInviteStateApprovedThread,
			},
			Action: "approve_thread",
		})
		if got.State != domain.PendingInviteStateApprovedThread {
			t.Fatalf("pendingInviteDecidedJSON.State = %q, want %q", got.State, domain.PendingInviteStateApprovedThread)
		}
		if !got.State.Valid() {
			t.Fatalf("pendingInviteDecidedJSON.State %q is not Valid()", got.State)
		}
	})
}
