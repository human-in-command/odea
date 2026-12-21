package delivery

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/v3fake"
)

// wireItem: a mailbox item written in the old dialect, as the server serves it.
func wireItem(raw json.RawMessage) json.RawMessage {
	var m any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		panic(err)
	}
	page := v3fake.Fixture("POST /api/v3/connector/wait",
		map[string]any{"sessions": []any{map[string]any{"items": []any{m}}}})
	pageMap, _ := page.(map[string]any)
	sessions, _ := pageMap["sessions"].([]any)
	session, _ := sessions[0].(map[string]any)
	items, _ := session["items"].([]any)
	b, err := encodeJSON(items[0])
	if err != nil {
		panic(err)
	}
	return b
}

func toFakeBody(body any) any {
	if body == nil {
		return nil
	}
	switch body.(type) {
	case map[string]any, string:
		return body
	}
	b, err := encodeJSON(body)
	if err != nil {
		return body
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return body
	}
	return out
}

func v3TimedCall(t *testing.T, fake func(method, path string, body any, timeout time.Duration, session int64) (any, error)) Call {
	t.Helper()
	tc := v3fake.TimedCall(t, fake)
	return func(method, path string, body any, timeout time.Duration, session int64) (any, error) {
		return tc(method, path, toFakeBody(body), timeout, session)
	}
}

func decodeTestJSON(t *testing.T, v any, dst any) {
	t.Helper()
	b, err := encodeJSON(v)
	if err != nil {
		t.Fatalf("encodeJSON: %v", err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		t.Fatalf("json.Unmarshal: %v (raw=%s)", err, b)
	}
}

func decodeGenericJSON(raw []byte) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func jsonNumberSafeEqual(a, b any) bool {
	return reflect.DeepEqual(normalizeTestJSONNumbers(a), normalizeTestJSONNumbers(b))
}

func normalizeTestJSONNumbers(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeTestJSONNumbers(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeTestJSONNumbers(val)
		}
		return out
	case json.Number:
		return string(x)
	case int:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case float64:
		return jsonPyFloat(x)
	default:
		return v
	}
}

type testStartReply struct {
	Code      int               `json:"code"`
	Output    string            `json:"output"`
	Env       map[string]string `json:"env"`
	SessionID int64             `json:"session_id"`
	Served    bool              `json:"served"`
	Refusal   string            `json:"refusal"`
}

func decodeTestAny(t *testing.T, raw string) any {
	t.Helper()
	var out any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decodeTestAny: %v", err)
	}
	return out
}
