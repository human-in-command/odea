package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type teamEventBusRecorder struct {
	channels []string
}

func (b *teamEventBusRecorder) Publish(_ context.Context, channel string, _ ports.Event) error {
	b.channels = append(b.channels, channel)
	return nil
}

func (b *teamEventBusRecorder) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

func TestPublishThreadEventRespectsTeamVisibility(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	owner := int64(3)
	team := int64(9)

	t.Run("participants-only thread omits team channel", func(t *testing.T) {
		t.Parallel()
		bus := &teamEventBusRecorder{}
		svc := NewMessagingService(nil, nil, nil, bus, nil)
		th := domain.Thread{ID: 42, OwnerUserID: &owner, TeamID: &team, TeamVisibility: "participants"}
		svc.publishThreadEvent(context.Background(), th, []int64{11}, []int64{3}, "message.created", map[string]any{"thread_id": 42}, now)

		if slices.Contains(bus.channels, "team_9") {
			t.Fatalf("participants-only thread must not publish to team_9, got %v", bus.channels)
		}
		if !slices.Contains(bus.channels, "thread_42") || !slices.Contains(bus.channels, "user_3") || !slices.Contains(bus.channels, "machine_11") {
			t.Fatalf("expected thread/user/machine channels, got %v", bus.channels)
		}
	})

	t.Run("team-visible thread includes team channel", func(t *testing.T) {
		t.Parallel()
		bus := &teamEventBusRecorder{}
		svc := NewMessagingService(nil, nil, nil, bus, nil)
		th := domain.Thread{ID: 42, OwnerUserID: &owner, TeamID: &team, TeamVisibility: "team"}
		svc.publishThreadEvent(context.Background(), th, nil, nil, "message.created", map[string]any{"thread_id": 42}, now)

		if !slices.Contains(bus.channels, "team_9") {
			t.Fatalf("team-visible thread must publish to team_9, got %v", bus.channels)
		}
	})
}
