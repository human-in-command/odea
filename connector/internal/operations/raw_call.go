package operations

import (
	"bytes"
	"encoding/json"
)

type RawCall func(method, path string, body any) (json.RawMessage, error)

func answered[T any](ops *Operations, method, path string, body any) (T, json.RawMessage, error) {
	var zero T
	answer, err := ops.raw(method, path, body)
	if err != nil {
		return zero, nil, err
	}
	var received any
	if len(answer) > 0 {
		received = answer
	}
	out, kept, err := decodeMessagingReply[T](received)
	if err != nil {
		return zero, nil, err
	}
	written, _ := kept.(json.RawMessage)
	return out, unescapeHTML(written), nil
}

// Odea embeds some stored values (card options) with <, > and & escaped;
// --json shows them in clear (#2029).
func unescapeHTML(raw json.RawMessage) json.RawMessage {
	if !bytes.Contains(raw, []byte(`\u00`)) {
		return raw
	}
	out := make(json.RawMessage, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' || i+1 == len(raw) {
			out = append(out, raw[i])
			continue
		}
		escape := raw[i:min(i+6, len(raw))]
		switch string(escape) {
		case `\u003c`:
			out, i = append(out, '<'), i+5
		case `\u003e`:
			out, i = append(out, '>'), i+5
		case `\u0026`:
			out, i = append(out, '&'), i+5
		default:
			out, i = append(out, raw[i], raw[i+1]), i+1
		}
	}
	return out
}
