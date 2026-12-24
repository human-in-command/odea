package orchestration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestRequestedHandoffPublishesOnceToTheOwnerScreens(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	sess := domain.SessionDetail{ID: 7, MachineID: 3, OwnerUserID: 42}
	created := domain.Handoff{ID: 9}

	t.Run("awaited note reaches the owner's screens and the machine", func(t *testing.T) {
		bus := &recordingEventBus{}
		s := &Service{bus: bus, clock: &stubClock{now: now}}
		s.publishRequestedHandoffResult(context.Background(), sess, created, nil, nil, true, now)
		if len(bus.events) != 2 {
			t.Fatalf("events = %d, want 2 (screens and machine)", len(bus.events))
		}
		ui, machine := bus.events[0], bus.events[1]
		if ui.Channel != "user_42" || ui.Type != string(domain.LiveTypeHandoffRequested) {
			t.Fatalf("screens event = channel %q type %q, want user_42 handoff.requested", ui.Channel, ui.Type)
		}
		if machine.Channel != MachineDeliveryChannel(3) || machine.Type != string(domain.LiveTypeHandoffRequested) {
			t.Fatalf("machine event = channel %q type %q, want the machine channel", machine.Channel, machine.Type)
		}
		var payload struct {
			HandoffID int64 `json:"handoff_id"`
			SessionID int64 `json:"session_id"`
		}
		if err := json.Unmarshal(ui.Payload, &payload); err != nil {
			t.Fatalf("decode screens payload: %v", err)
		}
		if payload.HandoffID != 9 || payload.SessionID != 7 {
			t.Fatalf("screens payload = %+v, want handoff 9 of session 7", payload)
		}
	})

	t.Run("no owner, no screens event", func(t *testing.T) {
		bus := &recordingEventBus{}
		s := &Service{bus: bus, clock: &stubClock{now: now}}
		s.publishRequestedHandoffResult(context.Background(), domain.SessionDetail{ID: 7, MachineID: 3}, created, nil, nil, false, now)
		for _, ev := range bus.events {
			if ev.Channel == "user_0" {
				t.Fatalf("published to user_0: %+v", ev)
			}
		}
	})
}
