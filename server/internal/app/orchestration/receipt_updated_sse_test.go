package orchestration

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type receiptUpdatedRepoStub struct {
	orchestrationports.DeliveryStateRepository
	orchestrationports.ConnectorDeliveryParityRepository
	orchestrationports.TurnWaitRepository
	orchestrationports.SecretReceiptRepository
	states   map[int64]domain.DeliverySessionState
	maxMsgID int64
	maxBCID  int64
	targets  []orchestrationports.ReceiptTarget
}

func (r *receiptUpdatedRepoStub) GetDeliverySessionStates(_ context.Context, _ []int64) (map[int64]domain.DeliverySessionState, error) {
	return r.states, nil
}
func (r *receiptUpdatedRepoStub) GetDeliverySessionState(_ context.Context, sid int64) (domain.DeliverySessionState, error) {
	return r.states[sid], nil
}
func (r *receiptUpdatedRepoStub) GetMaxDeliveryIDs(_ context.Context) (int64, int64, error) {
	return r.maxMsgID, r.maxBCID, nil
}
func (r *receiptUpdatedRepoStub) AdvanceDeliveryCursor(_ context.Context, _ int64, msgCursor, bcCursor int64, _ domain.WakeMode, _ time.Time) (int64, int64, error) {
	return msgCursor, bcCursor, nil
}
func (r *receiptUpdatedRepoStub) ListAckedReceiptTargets(_ context.Context, _ []int64, _ time.Time) ([]orchestrationports.ReceiptTarget, error) {
	return r.targets, nil
}
func (r *receiptUpdatedRepoStub) MarkSecretsReceivedUpTo(_ context.Context, _ int64, _ int64, _ time.Time) ([]int64, error) {
	return nil, nil
}

func TestAckConnectorDeliveryPublishesScopedReceiptUpdatedEvents(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	owner := int64(3)
	team := int64(9)
	otherTeam := int64(12)

	t.Run("includes thread_id/session_id and team channel for team-visible threads", func(t *testing.T) {
		t.Parallel()
		bus := &recordingEventBus{}
		repo := &receiptUpdatedRepoStub{
			states: map[int64]domain.DeliverySessionState{
				55: {SessionID: 55, MachineID: 10, WakeMode: domain.WakeModePush},
			},
			maxMsgID: 100,
			targets: []orchestrationports.ReceiptTarget{
				{
					SessionID:          55,
					ThreadID:           42,
					ReceivedUpto:       80,
					OwnerUserID:        &owner,
					TeamID:             &team,
					TeamVisibility:     "team",
					ParticipantUserIDs: []int64{3, 7},
				},
				{
					SessionID:          55,
					ThreadID:           43,
					ReceivedUpto:       81,
					OwnerUserID:        &owner,
					TeamID:             &otherTeam,
					TeamVisibility:     "participants",
					ParticipantUserIDs: []int64{3, 8},
				},
			},
		}
		svc := NewService(stubTxManager{}, Stores{
			DeliveryState:  repo,
			DeliveryParity: repo,
			TurnWaits:      repo,
			Secrets:        repo,
		}, nil, nil, nil, bus, &stubClock{now: now})

		actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 10, UserID: owner}
		results, err := svc.AckConnectorDelivery(context.Background(), actor, []ConnectorAckInput{{SessionID: 55, UpTo: "80.0"}})
		if err != nil {
			t.Fatalf("AckConnectorDelivery: %v", err)
		}
		if len(results) != 1 || !results[0].Taken {
			t.Fatalf("results = %+v, want 1 taken ack", results)
		}

		var ch42, ch43 []string
		for _, ev := range bus.events {
			if ev.Type != string(domain.LiveTypeReceiptUpdated) {
				t.Fatalf("unexpected event type %q", ev.Type)
			}
			var payload domain.LiveReceiptUpdated
			if err := json.Unmarshal(ev.Payload, &payload); err != nil {
				t.Fatalf("unmarshal payload: %v", err)
			}
			if payload.SessionID == nil || *payload.SessionID != 55 {
				t.Fatalf("expected session_id=55, got %+v", payload)
			}
			switch payload.ThreadID {
			case 42:
				ch42 = append(ch42, ev.Channel)
			case 43:
				ch43 = append(ch43, ev.Channel)
			default:
				t.Fatalf("unexpected thread_id in payload: %+v", payload)
			}
		}

		for _, wantCh := range []string{"user_3", "user_7", "team_9"} {
			if !slices.Contains(ch42, wantCh) {
				t.Fatalf("thread 42 channels %v missing %s", ch42, wantCh)
			}
		}
		if slices.Contains(ch43, "team_12") {
			t.Fatalf("participants-only thread 43 must not publish to team_12, got %v", ch43)
		}
		for _, wantCh := range []string{"user_3", "user_8"} {
			if !slices.Contains(ch43, wantCh) {
				t.Fatalf("thread 43 channels %v missing %s", ch43, wantCh)
			}
		}
	})
}
