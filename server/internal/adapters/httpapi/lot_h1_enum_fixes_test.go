package httpapi

import (
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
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

	t.Run("threadDetailParticipantResponse.state uses SessionState including will_not_answer", func(t *testing.T) {
		sid := int64(20)
		deliverer := "connector"
		b := &detailParticipantsBuilder{
			actor: domain.Actor{Kind: domain.ActorOperator, UserID: 1},
			now:   now,
			agentsMap: map[int64]httpx.AgentIdentityRow{
				2: {
					AgentID:     2,
					Name:        "claude",
					AgentType:   "claude",
					Machine:     "pc",
					OwnerUserID: 1,
					Handle:      "claude@pc",
				},
			},
			sessMap: map[int64]httpx.SessionRuntimeRow{
				sid: {
					Code:        "s20",
					AgentType:   "claude",
					Deliverer:   &deliverer,
					HeartbeatAt: &now,
					LastSeenAt:  now,
				},
			},
			deliveryStates: map[int64]domain.DeliverySessionState{
				sid: {Suspended: true},
			},
		}
		part := domain.ThreadParticipant{
			AgentID:     2,
			AgentName:   "claude",
			AgentType:   "claude",
			MachineName: "pc",
			OwnerUserID: 1,
			SessionID:   &sid,
			Role:        "member",
			JoinedAt:    now,
		}
		got, ok := b.participant(part)
		if !ok || got.State == nil {
			t.Fatalf("buildParticipant returned ok=%v, state=%v", ok, got.State)
		}
		if *got.State != domain.SessionStateWillNotAnswer {
			t.Fatalf("threadDetailParticipantResponse.State = %q, want %q", *got.State, domain.SessionStateWillNotAnswer)
		}
		if !got.State.Valid() {
			t.Fatalf("threadDetailParticipantResponse.State %q is not Valid()", *got.State)
		}
	})

	t.Run("pulseWakeupJSON.mode uses EffectiveWakeMode including on_message", func(t *testing.T) {
		sctx := pulseSessionContext{
			now:       now,
			isOwned:   true,
			hasOutage: false,
		}
		hibernated := ports.PulseOpenSessionRow{
			SessionID:  30,
			Code:       "s30",
			Hibernated: true,
			WakeMode:   domain.WakeModePush,
			StartedAt:  now,
			LastSeenAt: now,
		}
		got, _ := buildPulseSessionJSON(hibernated, sctx)
		if got.Wakeup.Mode != domain.EffectiveWakeModeOnMessage {
			t.Fatalf("pulseWakeupJSON.Mode = %q, want %q", got.Wakeup.Mode, domain.EffectiveWakeModeOnMessage)
		}
		if !got.Wakeup.Mode.Valid() {
			t.Fatalf("pulseWakeupJSON.Mode %q is not Valid()", got.Wakeup.Mode)
		}
	})

	t.Run("pendingInviteDecidedJSON.state uses PendingInviteState including approved_thread", func(t *testing.T) {
		got := pendingInviteDecidedToJSON(app.DecidePendingInviteResult{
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
