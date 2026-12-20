package httpapi

import (
	"encoding/json"
	"errors"
	"strings"

	"odea/server/internal/domain"
)

// eventData is the wire payload of a system event: the typed JSON of its event.
type eventData map[string]any

// normalizeSystemEvent prepares the (event, event_data) pair of a system message
// returned by the v3 messages endpoint: the typed event, as the screens read it.
//
// Decoding and required-field validation run in domain.DecodeThreadEvent. If a
// recognized event lacks a required field, normalizeSystemEvent returns
// ("", nil) so the client falls back cleanly to raw message content. An event
// kind the server does not know keeps its stored data as it is.
func normalizeSystemEvent(event string, rawEventData any, content string, causedByHandle string) (string, eventData) {
	ev := strings.TrimSpace(event)
	if ev == "" {
		return "", nil
	}

	var rawBytes json.RawMessage
	stored, _ := rawEventData.(map[string]any)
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
	var typed eventData
	if json.Unmarshal(raw, &typed) != nil || len(typed) == 0 {
		return string(decoded.Kind()), nil
	}
	return string(decoded.Kind()), typed
}
