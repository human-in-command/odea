package main

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/operations"
	"odea/connector/internal/pyjson"
)

func TestStopPurposeEdgeCases(t *testing.T) {
	payload := stopPayload("0.3.0")
	if payload.For != "0.3.0" || payload.Pour != "0.3.0" {
		t.Fatalf("stopPayload = %+v", payload)
	}
	for _, tc := range []struct {
		name string
		sig  json.RawMessage
		want string
	}{
		{"nil", nil, ""},
		{"non-object string", json.RawMessage(`"0.2.0"`), ""},
		{"non-object slice", json.RawMessage(`["0.2.0"]`), ""},
		{"for only", json.RawMessage(`{"for":"0.2.0"}`), "0.2.0"},
		{"pour only (older sender)", json.RawMessage(`{"pour":"0.1.0"}`), "0.1.0"},
		{"for wins over pour", json.RawMessage(`{"for":"0.2.0","pour":"0.1.0"}`), "0.2.0"},
		{"non-string for falls back to pour", json.RawMessage(`{"for":123,"pour":"0.1.0"}`), "0.1.0"},
		{"unknown keys ignored", json.RawMessage(`{"for":"0.2.0","extra":true}`), "0.2.0"},
		{"unknown key only", json.RawMessage(`{"autre":"0.2.0"}`), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := stopPurpose(tc.sig); got != tc.want {
				t.Fatalf("stopPurpose(%s) = %q, want %q", string(tc.sig), got, tc.want)
			}
		})
	}
}

func TestDrainSignalAndCallingSession(t *testing.T) {
	if ver, hints := drainSignal(nil); ver != "" || hints != nil {
		t.Fatalf("nil drainSignal = (%q, %v)", ver, hints)
	}
	if ver, hints := drainSignal(json.RawMessage(`{}`)); ver != "" || hints != nil {
		t.Fatalf("empty object drainSignal = (%q, %v)", ver, hints)
	}
	ver, hints := drainSignal(json.RawMessage(`{"update":" 0.2.0 ","hints":{"ODEA_SESSION_ID":" 42 ","EMPTY":"   "},"unknown_future_field":[1,2]}`))
	if ver != "0.2.0" || len(hints) != 1 || hints["ODEA_SESSION_ID"] != "42" {
		t.Fatalf("drainSignal raw = (%q, %v)", ver, hints)
	}
	partialVer, partialHints := drainSignal(json.RawMessage(`{"update":999,"hints":{"ODEA_SESSION_ID":"42","BAD":1}}`))
	if partialVer != "" || partialHints["ODEA_SESSION_ID"] != "42" {
		t.Fatalf("drainSignal partial non-string = (%q, %v)", partialVer, partialHints)
	}

	sv := &operations.Service{
		API: rawSessionsAPI(func(method, path string, _ any, _ int64) (any, error) {
			if method != "GET" || path != "/api/v3/connector/sessions" {
				t.Fatalf("unexpected API %s %s", method, path)
			}
			return pyjson.O("sessions", []any{
				pyjson.O("session_id", int64(41), "session_key", "key-41", "tool", "claude-code", "extra", "ignored"),
				pyjson.O("session_id", int64(42), "session_key", "key-42", "tool", "gemini", "unknown_nested", pyjson.O("a", 1)),
			}), nil
		}),
	}
	if got := callingSession(sv, 0, false, map[string]string{"ODEA_SESSION_ID": "42"}); got != "key-42" {
		t.Fatalf("callingSession(42) = %q, want %q", got, "key-42")
	}
	if got := callingSession(sv, 0, false, map[string]string{"ODEA_SESSION_ID": "999"}); got != "" {
		t.Fatalf("callingSession(999) = %q, want empty", got)
	}
	if got := callingSession(sv, 0, false, nil); got != "" {
		t.Fatalf("callingSession(nil) = %q, want empty", got)
	}
}

func rawSessionsAPI(fake func(method, path string, body any, session int64) (any, error)) operations.APICall {
	return func(_, method, path string, body any, session int64) (json.RawMessage, error) {
		answer, err := fake(method, path, body, session)
		if err != nil || answer == nil {
			return nil, err
		}
		return json.Marshal(answer)
	}
}
