package httpx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/ports"
)

// Fields follow the sorted JSON names, the order the former map encoder used.
type SseConnectedPayload struct {
	Channels   []string `json:"channels"`
	ServerTime string   `json:"server_time"`
	UserID     int64    `json:"user_id"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type sseChangeEnvelope struct {
	Channel    string          `json:"channel"`
	OccurredAt string          `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload,omitempty"`
	Type       string          `json:"type"`
}

const (
	DefaultSSEHeartbeatInterval = 25 * time.Second
)

// UIUserEventChannel returns the EventBus channel name for a given user ID.
func UIUserEventChannel(userID int64) string {
	return fmt.Sprintf("user_%d", userID)
}

// UITeamEventChannel returns the EventBus channel name for a given team ID.
func UITeamEventChannel(teamID int64) string {
	return fmt.Sprintf("team_%d", teamID)
}

func MarshalSSEChange(channel, evType string, rawPayload []byte, occurredAt time.Time) ([]byte, error) {
	envelope := sseChangeEnvelope{
		Channel:    channel,
		Type:       evType,
		OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano),
	}
	if len(rawPayload) > 0 && json.Valid(rawPayload) {
		envelope.Payload = json.RawMessage(rawPayload)
	}
	return json.Marshal(envelope)
}

func WriteSSEFrame(w http.ResponseWriter, rc *http.ResponseController, eventName string, data []byte) bool {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, data); err != nil {
		return false
	}
	if err := rc.Flush(); err != nil {
		return false
	}
	return true
}

// RelaySSE writes each event as a change frame and a ping at every beat, until
// the request ends, the subscription closes, a write fails or ended, asked at
// every beat, answers true. ended may be nil.
func RelaySSE(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, events <-chan ports.Event, beat time.Duration, ended func(context.Context) bool) {
	ticker := time.NewTicker(beat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			frameData, err := MarshalSSEChange(ev.Channel, ev.Type, ev.Payload, ev.OccurredAt)
			if err != nil {
				continue
			}
			if !WriteSSEFrame(w, rc, "odea.change", frameData) {
				return
			}
		case <-ticker.C:
			if ended != nil && ended(ctx) {
				return
			}
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}
