package ports

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

// Payloads stay under 7 KB, the PostgreSQL NOTIFY limit (8 KB), so NOTIFY and Valkey Pub/Sub behave alike:
// carry IDs and small deltas, never document bodies.
type Event struct {
	Channel    string
	Type       string
	Payload    []byte
	OccurredAt time.Time
}

// Events also closes when the bus loses its connection, since events may be missed:
// the caller reloads durable state and subscribes anew.
type Subscription interface {
	Events() <-chan Event
	Close() error
}

// EventBus broadcasts and receives ephemeral real-time events.
// Delivery is at-most-once; durable state always lives in PostgreSQL and
// clients catch up via monotonic message/breadcrumb cursors after reconnect.
type EventBus interface {
	Publish(ctx context.Context, channel string, event Event) error
	Subscribe(ctx context.Context, channels ...string) (Subscription, error)
}

// Channel is empty when one event goes to several channels.
func NewEvent(live domain.LiveEvent, channel string, at time.Time) (Event, error) {
	raw, err := json.Marshal(live)
	if err != nil {
		return Event{}, err
	}
	return Event{Channel: channel, Type: string(live.LiveEventType()), Payload: raw, OccurredAt: at}, nil
}
