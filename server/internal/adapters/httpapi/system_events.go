package httpapi

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"

	"odea/server/internal/domain"
)

// eventData is the legacy wire payload of a system event served to the web
// client in PR 1 while the UI still reads French keys.
type eventData map[string]any

// normalizeSystemEvent prepares the (event, event_data) pair for a system
// message returned by the v3 messages endpoint so the web client's event
// renderer receives the structured payload keys it expects.
//
// Decoding and required-field validation run in domain.DecodeThreadEvent. If a
// recognized event lacks a required field, normalizeSystemEvent returns
// ("", nil) so the client falls back cleanly to raw message content.
func normalizeSystemEvent(event string, rawEventData any, content string, causedByHandle string) (string, eventData) {
	ev := strings.TrimSpace(event)
	if ev == "" {
		return "", nil
	}

	d := make(eventData)
	var rawBytes json.RawMessage
	if m, ok := rawEventData.(map[string]any); ok && len(m) > 0 {
		maps.Copy(d, m)
		if b, err := json.Marshal(m); err == nil {
			rawBytes = b
		}
	}

	decoded, err := domain.DecodeThreadEvent(ev, rawBytes, content, causedByHandle)
	if errors.Is(err, domain.ErrUnknownEventKind) {
		if len(d) == 0 {
			return ev, nil
		}
		return ev, d
	}
	if err != nil {
		return "", nil
	}

	if wt, ok := decoded.(domain.WaitingTurnEvent); ok && wt.Empty {
		return string(decoded.Kind()), nil
	}
	if domain.ShownAsText(decoded) {
		return "", nil
	}
	projectLegacyEventData(d, decoded)
	if len(d) == 0 {
		return string(decoded.Kind()), nil
	}
	return string(decoded.Kind()), d
}
