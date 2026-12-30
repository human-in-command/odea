package operations

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"odea/connector/internal/api"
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
	return out, asShown(written), nil
}

func answeredRuntime[T any](ops *Operations, method, path string, body any) (T, json.RawMessage, error) {
	var out T
	answer, err := ops.raw(method, path, body)
	if err != nil {
		return out, nil, err
	}
	answer = bytes.TrimSpace(answer)
	switch {
	case isFalsyJSONRaw(answer):
		answer = json.RawMessage("{}")
	case !isJSONObjectRaw(answer):
		return out, nil, &OperationError{"AttributeError"}
	}
	_ = decodeRuntimeJSON(answer, &out)
	return out, asShown(answer), nil
}

// --json shows in clear the <, > and & Odea escapes in stored values, and keeps
// the notation of decimal numbers (1e-05, not 0.00001) (#2029).
func asShown(raw json.RawMessage) json.RawMessage {
	out := make(json.RawMessage, 0, len(raw))
	inText := false
	for i := 0; i < len(raw); i++ {
		switch {
		case inText && raw[i] == '\\' && i+1 < len(raw):
			switch string(raw[i:min(i+6, len(raw))]) {
			case `\u003c`:
				out, i = append(out, '<'), i+5
			case `\u003e`:
				out, i = append(out, '>'), i+5
			case `\u0026`:
				out, i = append(out, '&'), i+5
			default:
				out, i = append(out, raw[i], raw[i+1]), i+1
			}
		case !inText && (raw[i] == '-' || raw[i] >= '0' && raw[i] <= '9'):
			end := i + 1
			for end < len(raw) && strings.IndexByte("0123456789+-.eE", raw[end]) >= 0 {
				end++
			}
			out, i = append(out, shownNumber(string(raw[i:end]))...), end-1
		default:
			inText = inText != (raw[i] == '"')
			out = append(out, raw[i])
		}
	}
	return out
}

func shownRefusal(refusal *api.Refusal) json.RawMessage {
	if refusal == nil || len(bytes.TrimSpace(refusal.Raw)) == 0 {
		return json.RawMessage("{}")
	}
	return asShown(refusal.Raw)
}

func shownNumber(number string) string {
	if !strings.ContainsAny(number, ".eE") {
		return number
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return number
	}
	return formatPyFloat(value)
}
