package httpx

import (
	"encoding/json"
	"errors"
	"strings"

	"odea/server/internal/domain"
)

// EventData is the data of a system event between its decoding and its serving:
// the masks and the session names walk it whole, and an event this server does
// not know keeps the shape it was stored with, so no struct holds it. What is
// served is typed by event name (ServedEventData).
type EventData = domain.LineFields

// NormalizeSystemEvent prepares the (event, event_data) pair of a system message
// returned by the v3 messages endpoint: the typed event, as the screens read it.
//
// Decoding and required-field validation run in domain.DecodeThreadEvent. If a
// recognized event lacks a required field, normalizeSystemEvent returns
// ("", nil) so the client falls back cleanly to raw message content. An event
// kind the server does not know keeps its stored data as it is.
func NormalizeSystemEvent(event string, rawEventData any, content string, causedByHandle string) (string, EventData) {
	ev := strings.TrimSpace(event)
	if ev == "" {
		return "", nil
	}

	var rawBytes json.RawMessage
	stored, _ := rawEventData.(EventData)
	if len(stored) > 0 {
		if b, err := json.Marshal(stored); err == nil {
			rawBytes = b
		}
	}

	decoded, err := domain.DecodeThreadEvent(ev, rawBytes, content, causedByHandle)
	if errors.Is(err, domain.ErrUnknownEventKind) {
		if len(stored) == 0 {
			return ev, nil
		}
		return ev, stored
	}
	if err != nil {
		return "", nil
	}

	if wt, ok := decoded.(domain.WaitingTurnEvent); ok && wt.Empty {
		return string(decoded.Kind()), nil
	}
	raw, err := json.Marshal(decoded)
	if err != nil {
		return "", nil
	}
	var typed EventData
	if json.Unmarshal(raw, &typed) != nil || len(typed) == 0 {
		return string(decoded.Kind()), nil
	}
	return string(decoded.Kind()), typed
}
