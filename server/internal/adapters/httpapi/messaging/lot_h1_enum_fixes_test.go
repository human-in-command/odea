package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"testing"
	"time"
)

func TestLotH1EnumFixes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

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
}
