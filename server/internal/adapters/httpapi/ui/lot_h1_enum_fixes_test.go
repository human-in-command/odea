package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestLotH1OverviewSessionStateEnumFix(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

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
		t.Fatalf("OverviewSession.State = %q, want %q", got.State, domain.SessionStateWillNotAnswer)
	}
	if !got.State.Valid() {
		t.Fatalf("OverviewSession.State %q is not Valid()", got.State)
	}
}
