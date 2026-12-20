package apiv3

import (
	"encoding/json"
	"testing"
)

func TestOptionalNullRoundTripAndDistinctStates(t *testing.T) {
	t.Parallel()

	type box struct {
		Text     OptionalNull[string]        `json:"text,omitzero"`
		Presence OptionalNull[PresenceState] `json:"presence,omitzero"`
	}

	cases := []struct {
		name        string
		raw         string
		wantTextSet bool
		wantTextVal *string
		wantPresSet bool
		wantPresVal *PresenceState
	}{
		{
			name: "absent",
			raw:  `{}`,
		},
		{
			name:        "explicit_null",
			raw:         `{"text":null,"presence":null}`,
			wantTextSet: true,
			wantPresSet: true,
		},
		{
			name:        "present_values_including_unknown_enum",
			raw:         `{"text":"hello","presence":"future_presence"}`,
			wantTextSet: true,
			wantTextVal: ptrStr("hello"),
			wantPresSet: true,
			wantPresVal: ptrPres("future_presence"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b box
			if err := json.Unmarshal([]byte(tc.raw), &b); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.raw, err)
			}
			if b.Text.IsSet() != tc.wantTextSet || b.Text.IsZero() == tc.wantTextSet {
				t.Fatalf("Text.IsSet=%v IsZero=%v, want set=%v", b.Text.IsSet(), b.Text.IsZero(), tc.wantTextSet)
			}
			if (b.Text.Ptr() == nil) != (tc.wantTextVal == nil) || (tc.wantTextVal != nil && *b.Text.Ptr() != *tc.wantTextVal) {
				t.Fatalf("Text.Ptr=%v, want %v", b.Text.Ptr(), tc.wantTextVal)
			}
			if b.Presence.IsSet() != tc.wantPresSet || b.Presence.IsZero() == tc.wantPresSet {
				t.Fatalf("Presence.IsSet=%v IsZero=%v, want set=%v", b.Presence.IsSet(), b.Presence.IsZero(), tc.wantPresSet)
			}
			if (b.Presence.Ptr() == nil) != (tc.wantPresVal == nil) || (tc.wantPresVal != nil && *b.Presence.Ptr() != *tc.wantPresVal) {
				t.Fatalf("Presence.Ptr=%v, want %v", b.Presence.Ptr(), tc.wantPresVal)
			}
			got, err := json.Marshal(b)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.raw {
				t.Fatalf("round-trip bytes:\n got %s\nwant %s", got, tc.raw)
			}
		})
	}

	var wrong box
	if err := json.Unmarshal([]byte(`{"text":123}`), &wrong); err == nil {
		t.Fatal("expected error for wrong type inside OptionalNull[string]")
	}
}

func ptrStr(v string) *string                { return &v }
func ptrPres(v PresenceState) *PresenceState { return &v }
