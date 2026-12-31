package runtime

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
)

type recordingBus struct {
	ports.EventBus
	events []ports.Event
}

func (b *recordingBus) Publish(_ context.Context, _ string, ev ports.Event) error {
	b.events = append(b.events, ev)
	return nil
}

// Both heartbeat events list the sessions the tick accepted, with their values,
// and no refused one, on the machine owner's channel only.
func TestHeartbeatEventsCarryTheAcceptedSessionsValues(t *testing.T) {
	t.Parallel()
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5}
	repo := &metricBindStubRepo{guards: map[int64]runtimeports.ConnectorSessionGuard{
		1: {SessionID: 1, MachineID: 5},
		2: {SessionID: 2, MachineID: 6},
		3: {SessionID: 3, MachineID: 5, Ended: true},
		4: {SessionID: 4, MachineID: 5},
	}}
	bus := &recordingBus{}
	svc := NewService(stubTxManager{}, Stores{ConnectorBatch: repo, ConnectorTelemetry: repo}, nil, nil, bus, &stubClock{now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}, quietNeighbours{}, quietNeighbours{})

	ticks := map[domain.LiveEventType]func() error{
		domain.LiveTypeSessionMetrics: func() error {
			_, err := svc.PutConnectorSessionMetrics(context.Background(), actor,
				[]ConnectorSessionMetricInput{{SessionID: 1}, {SessionID: 2}, {SessionID: 3}, {SessionID: 4}})
			return err
		},
		domain.LiveTypeSessionActivity: func() error {
			_, err := svc.PutConnectorActivity(context.Background(), actor,
				[]ConnectorActivityInput{{SessionID: 1}, {SessionID: 2}, {SessionID: 3}, {SessionID: 4}})
			return err
		},
	}
	for kind, tick := range ticks {
		bus.events = nil
		if err := tick(); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(bus.events) != 1 || bus.events[0].Type != string(kind) || bus.events[0].Channel != "user_7" {
			t.Fatalf("%s: events = %+v", kind, bus.events)
		}
		var payload struct {
			Sessions []struct {
				SessionID int64 `json:"session_id"`
				Metrics   struct {
					Percent int `json:"percent"`
				} `json:"metrics"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(bus.events[0].Payload, &payload); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		got := map[int64]int{}
		for _, s := range payload.Sessions {
			got[s.SessionID] = s.Metrics.Percent
		}
		if len(got) != 2 || got[1] != 10 || got[4] != 40 {
			t.Fatalf("%s: sessions = %v, want 1 at 10%% and 4 at 40%%", kind, got)
		}
	}
}
