package messaging

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type screensEventBus struct {
	events []ports.Event
}

func (b *screensEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *screensEventBus) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

type screensThreadQueries struct {
	messagingports.ThreadQueryRepository
	thread domain.Thread
}

func (q screensThreadQueries) GetThread(context.Context, int64) (domain.Thread, error) {
	return q.thread, nil
}

type screensParticipantReads struct {
	messagingports.ParticipantReadRepository
	parts []domain.ThreadParticipant
}

func (r screensParticipantReads) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return r.parts, nil
}

func TestPublishThreadScreensEventReachesOnlyThoseWhoReadTheThread(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	owner, team := int64(3), int64(9)
	parts := []domain.ThreadParticipant{{MachineID: 11, OwnerUserID: 5}}

	t.Run("participants-only thread reaches owner and participants, no team, no machine", func(t *testing.T) {
		t.Parallel()
		bus := &screensEventBus{}
		thread := domain.Thread{ID: 42, OwnerUserID: &owner, TeamID: &team, TeamVisibility: "participants"}
		svc := NewService(nil, Stores{
			ThreadQueries:    screensThreadQueries{thread: thread},
			ParticipantReads: screensParticipantReads{parts: parts},
		}, nil, bus, nil)
		svc.PublishThreadScreensEvent(context.Background(), 42, domain.LiveMessageCreated{ThreadID: 42, MessageID: 7, HandoffID: 8, Event: "invited"}, now)

		var channels []string
		for _, ev := range bus.events {
			channels = append(channels, ev.Channel)
		}
		for _, want := range []string{"thread_42", "user_3", "user_5"} {
			if !slices.Contains(channels, want) {
				t.Fatalf("channels = %v, want %s among them", channels, want)
			}
		}
		for _, banned := range []string{"team_9", "machine_11", "user_99"} {
			if slices.Contains(channels, banned) {
				t.Fatalf("channels = %v, must not contain %s", channels, banned)
			}
		}
	})

	t.Run("team-visible thread also reaches its team", func(t *testing.T) {
		t.Parallel()
		bus := &screensEventBus{}
		thread := domain.Thread{ID: 42, OwnerUserID: &owner, TeamID: &team, TeamVisibility: "team"}
		svc := NewService(nil, Stores{
			ThreadQueries:    screensThreadQueries{thread: thread},
			ParticipantReads: screensParticipantReads{parts: parts},
		}, nil, bus, nil)
		svc.PublishThreadScreensEvent(context.Background(), 42, domain.LiveMessageCreated{ThreadID: 42, MessageID: 7, HandoffID: 8, Event: "invited"}, now)

		var channels []string
		for _, ev := range bus.events {
			channels = append(channels, ev.Channel)
		}
		if !slices.Contains(channels, "team_9") {
			t.Fatalf("channels = %v, want team_9", channels)
		}
	})

	t.Run("payload carries identifiers and the event code only", func(t *testing.T) {
		t.Parallel()
		bus := &screensEventBus{}
		thread := domain.Thread{ID: 42, OwnerUserID: &owner}
		svc := NewService(nil, Stores{
			ThreadQueries:    screensThreadQueries{thread: thread},
			ParticipantReads: screensParticipantReads{parts: parts},
		}, nil, bus, nil)
		svc.PublishThreadScreensEvent(context.Background(), 42, domain.LiveMessageCreated{ThreadID: 42, MessageID: 7, HandoffID: 8, Event: "invited"}, now)
		if len(bus.events) == 0 {
			t.Fatal("no event published")
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(bus.events[0].Payload, &got); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		keys := make([]string, 0, len(got))
		for k := range got {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"event", "handoff_id", "message_id", "thread_id"}) {
			t.Fatalf("payload keys = %v, want identifiers and the line's event code only", keys)
		}
	})
}
