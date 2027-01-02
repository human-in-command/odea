package handoff

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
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
		if machine.Channel != shared.MachineDeliveryChannel(3) || machine.Type != string(domain.LiveTypeHandoffRequested) {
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

func handoffRequestedEvents(bus *recordingEventBus) map[string]int {
	counts := map[string]int{}
	for _, ev := range bus.events {
		if ev.Type == string(domain.LiveTypeHandoffRequested) {
			counts[ev.Channel]++
		}
	}
	return counts
}

func TestRequestedHandoffWithoutNoteReachesScreensAndMachine(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	bus := &recordingEventBus{}
	h.svc.bus = bus
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if _, err := h.svc.RequestHandoff(h.ctx, owner, h.sess.ID, RequestHandoffInput{Reason: "relay"}); err != nil {
		t.Fatalf("RequestHandoff: %v", err)
	}
	got := handoffRequestedEvents(bus)
	if got["user_1"] != 1 || got["machine_10"] != 1 || len(got) != 2 {
		t.Fatalf("handoff.requested per channel = %v, want one on user_1 and one on machine_10", got)
	}
}

type agoraLaunchedGuardRelay struct {
	handoffports.HandoffRelayRepository
}

func (r agoraLaunchedGuardRelay) GetSessionAutoHandoffGuard(ctx context.Context, sessionID int64) (domain.AutoHandoffGuard, error) {
	guard, err := r.HandoffRelayRepository.GetSessionAutoHandoffGuard(ctx, sessionID)
	guard.LaunchedByAgora = true
	return guard, err
}

func TestAutomaticHandoffPublishesOnceToTheOwnerScreens(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	bus := &recordingEventBus{}
	h.svc.bus = bus
	h.svc.stores.HandoffRelay = agoraLaunchedGuardRelay{HandoffRelayRepository: h.svc.stores.HandoffRelay}
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	used, max := 120000, 200000
	it := runtimeapp.ConnectorSessionMetricInput{SessionID: h.sess.ID, ContextUsed: &used, ContextMax: &max}
	cfg := domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 100000}

	triggered := h.svc.MaybeTriggerAutoHandoffs(h.ctx, actor, []runtimeapp.AutoHandoffMetricItem{{Input: it}}, cfg, h.now)
	if len(triggered) != 1 || !triggered[0] {
		t.Fatal("automatic handoff not triggered")
	}
	got := handoffRequestedEvents(bus)
	if got["user_1"] != 1 {
		t.Fatalf("handoff.requested on user_1 = %d, want exactly 1 (all: %v)", got["user_1"], got)
	}
}
