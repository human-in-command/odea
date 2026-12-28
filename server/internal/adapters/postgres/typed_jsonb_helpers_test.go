package postgres

import "testing"

func TestParseActionResultSessionID(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		raw     string
		wantID  int64
		wantKey bool
	}{
		{"empty", "", 0, false},
		{"no key", `{"status":"done"}`, 0, false},
		{"null value", `{"session_id":null}`, 0, false},
		{"numeric", `{"session_id":42}`, 42, true},
		{"string digits", `{"session_id":" 42 "}`, 42, true},
		{"zero", `{"session_id":0}`, 0, true},
		{"negative", `{"session_id":-5}`, 0, true},
		{"non-numeric", `{"session_id":"sk-abc"}`, 0, true},
		{"too long", `{"session_id":"1234567890123456789"}`, 0, true},
		{"float", `{"session_id":42.5}`, 0, true},
		{"invalid json", `{`, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotID, gotKey := parseActionResultSessionID([]byte(tc.raw))
			var num int64
			if gotID != nil {
				num = *gotID
			}
			if num != tc.wantID || gotKey != tc.wantKey {
				t.Fatalf("parseActionResultSessionID(%q) = (%d, %v), want (%d, %v)", tc.raw, num, gotKey, tc.wantID, tc.wantKey)
			}
		})
	}
}

func TestHandoffCreditSwitchValue(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		explicit bool
		params   string
		want     bool
	}{
		{"explicit true", true, ``, true},
		{"json bool true", false, `{"credit_switch":true}`, true},
		{"json string true", false, `{"credit_switch":"true"}`, true},
		{"json bool false", false, `{"credit_switch":false}`, false},
		{"absent", false, `{"tool":"gemini"}`, false},
		{"empty", false, ``, false},
		{"invalid json", false, `{`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := handoffCreditSwitchValue(tc.explicit, []byte(tc.params)); got != tc.want {
				t.Fatalf("handoffCreditSwitchValue(%v, %q) = %v, want %v", tc.explicit, tc.params, got, tc.want)
			}
		})
	}
}
