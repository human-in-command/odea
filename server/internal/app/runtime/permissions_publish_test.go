package runtime

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func TestPermissionDecidedPublishesOnRequestAndOwnerChannels(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	bus := &recordingEventBus{}
	svc := &Service{bus: bus, clock: &stubClock{now: now}}
	updated := domain.PermissionRequest{RequestID: "req-1", State: "answered", Decision: "allow"}

	svc.publishPermissionDecided(context.Background(), updated, 42, now)

	if len(bus.events) != 2 {
		t.Fatalf("events = %d, want 2 (connector and owner screens)", len(bus.events))
	}
	if bus.events[0].Channel != shared.PermissionChannel("req-1") || bus.events[1].Channel != "user_42" {
		t.Fatalf("channels = %q, %q; want the request channel then user_42", bus.events[0].Channel, bus.events[1].Channel)
	}
	for _, event := range bus.events {
		if event.Type != string(domain.LiveTypePermissionDecided) {
			t.Fatalf("type = %q, want permission.decided", event.Type)
		}
	}
}

func TestPermissionClosedPublishesOnOwnerChannelWhenKnown(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.Run("owner known", func(t *testing.T) {
		bus := &recordingEventBus{}
		svc := &Service{bus: bus, clock: &stubClock{now: now}}
		svc.publishPermissionClosed(context.Background(), "req-2", "withdrawn", 42, now)
		if len(bus.events) != 2 {
			t.Fatalf("events = %d, want 2 (connector and owner screens)", len(bus.events))
		}
		if bus.events[0].Channel != shared.PermissionChannel("req-2") || bus.events[1].Channel != "user_42" {
			t.Fatalf("channels = %q, %q; want the request channel then user_42", bus.events[0].Channel, bus.events[1].Channel)
		}
		for _, event := range bus.events {
			if event.Type != string(domain.LiveTypePermissionClosed) {
				t.Fatalf("type = %q, want permission.closed", event.Type)
			}
		}
	})

	t.Run("owner unknown", func(t *testing.T) {
		bus := &recordingEventBus{}
		svc := &Service{bus: bus, clock: &stubClock{now: now}}
		svc.publishPermissionClosed(context.Background(), "req-3", "expired", 0, now)
		if len(bus.events) != 1 || bus.events[0].Channel != shared.PermissionChannel("req-3") {
			t.Fatalf("events = %+v, want only the request channel", bus.events)
		}
	})
}
