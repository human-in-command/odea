package session

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

// TestSessionEndReasonWireParity proves that typing EndReason as
// *apiv3.SessionEndReason on deleteSessionResponseJSON and uiSessionItem writes
// the exact same JSON bytes as the previous untyped / *string fields.
func TestSessionEndReasonWireParity(t *testing.T) {
	at := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	type legacyDeleteResponseJSON struct {
		SessionID int64 `json:"session_id"`
		EndedAt   any   `json:"ended_at"`
		EndReason any   `json:"end_reason"`
		Reason    any   `json:"reason"`
	}

	deleteCases := []struct {
		name   string
		reason apiv3.SessionEndReason
		want   string
	}{
		{name: "empty", reason: "", want: `"end_reason":null`},
		{name: "written", reason: apiv3.SessionEndStopRequested, want: `"end_reason":"stop_requested"`},
		{name: "legacy_detached", reason: apiv3.SessionEndDetached, want: `"end_reason":"detached"`},
	}

	for _, tc := range deleteCases {
		t.Run("delete_"+tc.name, func(t *testing.T) {
			oldPayload := legacyDeleteResponseJSON{
				SessionID: 42,
				EndedAt:   at.Format(time.RFC3339Nano),
				EndReason: legacyNullableString(string(tc.reason)),
				Reason:    legacyNullableString("manual stop"),
			}
			newPayload := deleteSessionResponseJSON{
				SessionID: 42,
				EndedAt:   httpx.NullableTimeStr(&at),
				EndReason: NullableSessionEndReason(tc.reason),
				Reason:    httpx.NullableStrPtr("manual stop"),
			}
			oldBytes, err := json.Marshal(oldPayload)
			if err != nil {
				t.Fatalf("marshal legacy delete payload: %v", err)
			}
			newBytes, err := json.Marshal(newPayload)
			if err != nil {
				t.Fatalf("marshal typed delete payload: %v", err)
			}
			if !bytes.Equal(oldBytes, newBytes) {
				t.Fatalf("delete JSON mismatch:\nold: %s\nnew: %s", oldBytes, newBytes)
			}
			if !bytes.Contains(newBytes, []byte(tc.want)) {
				t.Fatalf("missing %s in %s", tc.want, newBytes)
			}
		})
	}

	type legacyUISessionEnd struct {
		EndReason *string `json:"end_reason"`
	}
	type typedUISessionEnd struct {
		EndReason *apiv3.SessionEndReason `json:"end_reason"`
	}

	strPtr := func(s string) *string { return &s }
	uiCases := []struct {
		name string
		raw  *string
		want string
	}{
		{name: "nil", raw: nil, want: `"end_reason":null`},
		{name: "written", raw: strPtr(string(apiv3.SessionEndHandoff)), want: `"end_reason":"handoff"`},
		{name: "legacy_detached", raw: strPtr(string(apiv3.SessionEndDetached)), want: `"end_reason":"detached"`},
	}

	for _, tc := range uiCases {
		t.Run("ui_item_"+tc.name, func(t *testing.T) {
			oldBytes, err := json.Marshal(legacyUISessionEnd{EndReason: tc.raw})
			if err != nil {
				t.Fatalf("marshal legacy ui item: %v", err)
			}
			newBytes, err := json.Marshal(typedUISessionEnd{EndReason: uiSessionEndReasonPtr(tc.raw)})
			if err != nil {
				t.Fatalf("marshal typed ui item: %v", err)
			}
			if !bytes.Equal(oldBytes, newBytes) {
				t.Fatalf("ui item JSON mismatch:\nold: %s\nnew: %s", oldBytes, newBytes)
			}
			if !bytes.Contains(newBytes, []byte(tc.want)) {
				t.Fatalf("missing %s in %s", tc.want, newBytes)
			}
		})
	}
}

// legacyNullableString is the former untyped helper the delete response used.
func legacyNullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
