package delivery

import (
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func TestDecodeDeclareSessionTolerance(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	cases := []struct {
		name       string
		raw        string
		wantHasSID bool
		wantSID    int64
		wantCode   string
		wantRole   string
		wantName   string
		wantWake   *string
	}{
		{
			name: "canonical_with_extra_and_unknown_enums",
			raw: `{
				"session_id": 42,
				"code": "ab12c",
				"outcome": "future_outcome",
				"adapter": "claude-code",
				"wake_mode": "push",
				"role": "worker",
				"relaunch_state": "future_relaunch",
				"relaunch_of": null,
				"relaunch_of_code": null,
				"repository_id": 7,
				"identity": {
					"handle": "dev@sentinel",
					"name": "dev",
					"machine": "sentinel",
					"agent_type": "claude-code",
					"repo": "odea"
				},
				"extra_field": true
			}`,
			wantHasSID: true,
			wantSID:    42,
			wantCode:   "ab12c",
			wantRole:   "worker",
			wantName:   "dev",
			wantWake:   strPtr("push"),
		},
		{
			name:       "empty_wake_mode_preserved_as_non_nil",
			raw:        `{"session_id": 7, "code": "xy12z", "wake_mode": "", "identity": {"name": "a"}}`,
			wantHasSID: true,
			wantSID:    7,
			wantCode:   "xy12z",
			wantName:   "a",
			wantWake:   strPtr(""),
		},
		{
			name:       "null_wake_mode_preserved_as_nil",
			raw:        `{"session_id": 8, "code": "xy12z", "wake_mode": null, "identity": {"name": "a"}}`,
			wantHasSID: true,
			wantSID:    8,
			wantCode:   "xy12z",
			wantName:   "a",
			wantWake:   nil,
		},
		{
			name:       "bool_session_id_rejected",
			raw:        `{"session_id": true, "code": "ab12c"}`,
			wantHasSID: false,
		},
		{
			name:       "zero_session_id_fallback",
			raw:        `{"session_id": 0, "code": "ab12c"}`,
			wantHasSID: true,
			wantSID:    0,
			wantCode:   "ab12c",
		},
		{
			name:       "wrong_types_fall_back_to_tolerant",
			raw:        `{"session_id": 9, "code": 123, "role": 456, "identity": {"name": 789}}`,
			wantHasSID: true,
			wantSID:    9,
			wantCode:   "123",
			wantRole:   "456",
			wantName:   "789",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := decodeTestAny(t, tc.raw)
			for _, got := range []decodedDeclareSession{
				decodeDeclareSession([]byte(tc.raw), parsed),
				decodeDeclareSession(nil, parsed),
			} {
				if got.hasSID != tc.wantHasSID {
					t.Fatalf("hasSID = %v, want %v", got.hasSID, tc.wantHasSID)
				}
				if !tc.wantHasSID {
					continue
				}
				if got.sid != tc.wantSID || got.code != tc.wantCode || got.role != tc.wantRole || got.name != tc.wantName {
					t.Fatalf("got = (%d,%q,%q,%q), want (%d,%q,%q,%q)",
						got.sid, got.code, got.role, got.name, tc.wantSID, tc.wantCode, tc.wantRole, tc.wantName)
				}
				if (got.wake == nil) != (tc.wantWake == nil) || (got.wake != nil && *got.wake != *tc.wantWake) {
					t.Fatalf("wake = %v, want %v", got.wake, tc.wantWake)
				}
			}
		})
	}
}

func TestWelcomeReadSheetAndEndCheckCallRawRoundTrip(t *testing.T) {
	t.Run("readSheet_via_CallRaw", func(t *testing.T) {
		rawBody := `{"session_id":61,"code":"c1","text":"Hello sheet\n\n","welcome":"Hello sheet\n\n","access":"command","extra":1}`
		callRaw := withMemoryDeliveryCallRaw(t, func(r *http.Request) (int, string) {
			if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/api/v3/sessions/61/welcome") {
				t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			return http.StatusOK, rawBody
		})
		w := &Welcome{CallRaw: callRaw}
		got, err := w.ReadWelcomeSheet(61, false)
		if err != nil {
			t.Fatalf("ReadWelcomeSheet: %v", err)
		}
		if got != "Hello sheet" {
			t.Fatalf("ReadWelcomeSheet = %q, want %q", got, "Hello sheet")
		}
	})

	t.Run("readSheet_wrong_type_falls_back_to_tolerant", func(t *testing.T) {
		rawBody := `{"session_id":61,"text":12345}`
		callRaw := withMemoryDeliveryCallRaw(t, func(r *http.Request) (int, string) {
			return http.StatusOK, rawBody
		})
		w := &Welcome{CallRaw: callRaw}
		got, err := w.ReadWelcomeSheet(61, false)
		if err != nil {
			t.Fatalf("ReadWelcomeSheet: %v", err)
		}
		if got != "12345" {
			t.Fatalf("ReadWelcomeSheet = %q, want %q", got, "12345")
		}
	})

	t.Run("end_check_via_CallRaw", func(t *testing.T) {
		responses := []string{
			`{"ask":true,"question":"Update project sheet?","repository_id":9,"display_name":"odea","current_version":0,"describe":"d","edit":"e","verify":"v","extra":1}`,
			`{"ask":false,"reason":"already_asked","question":null}`,
			`{"ask":1,"question":999}`,
		}
		idx := 0
		callRaw := withMemoryDeliveryCallRaw(t, func(r *http.Request) (int, string) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/v3/sessions/77/repository-end-check" {
				t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			body := responses[idx]
			idx++
			return http.StatusOK, body
		})
		for i, want := range []struct {
			ask bool
			q   string
		}{
			{true, "Update project sheet?"},
			{false, ""},
			{true, "999"},
		} {
			w := &Welcome{
				CallRaw: callRaw,
				Machine: machine.LocalePath(),
				Head:    func(string) (string, string) { return "main", "abc" },
				Merged:  func(string, string, string) (bool, string, int) { return true, "main", 1 },
			}
			w.recordBaseline(77, "k-77", "/repo")
			ask, q := w.EndCheckForSession(77, "k-77")
			if ask != want.ask || q != want.q {
				t.Fatalf("case %d: got (%v, %q), want (%v, %q)", i, ask, q, want.ask, want.q)
			}
		}
	})
}

func TestDeclareSessionEndToEndCallRaw(t *testing.T) {
	callRaw := withMemoryDeliveryCallRaw(t, func(r *http.Request) (int, string) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v3/sessions" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		return http.StatusOK, `{"session_id":88,"code":"zz99a","outcome":"created","adapter":"claude-code","wake_mode":"push","role":"dev","relaunch_state":"none","relaunch_of":null,"relaunch_of_code":null,"repository_id":5,"identity":{"handle":"dev@m","name":"dev","machine":"m","agent_type":"claude-code","repo":"odea"}}`
	})
	w := &Welcome{
		CallRaw: callRaw,
		Machine: machine.LocalePath(),
		Root:    func(string) string { return "/repo" },
		Remote:  func(string) string { return "origin" },
		Head:    func(string) (string, string) { return "main", "sha1" },
		Tools:   []contract.Tool{},
	}
	sig := contract.Signal{Tool: "claude-code", Key: "k-88", Cwd: "/repo", PID: 4242, WithPID: true}
	raw, rep, err := w.declareRaw(sig, "odea")
	if err != nil {
		t.Fatalf("declareRaw: %v", err)
	}
	dec := decodeDeclareSession(raw, rep)
	if !dec.hasSID || dec.sid != 88 || dec.code != "zz99a" {
		t.Fatalf("unexpected decoded session: %+v", dec)
	}
	if b := w.lookupBaseline(88, "k-88"); b == nil || b.StartSHA != "sha1" {
		t.Fatalf("expected recorded baseline for session 88, got %+v", b)
	}
}

func TestDeliveryDecodeMissingIdentity(t *testing.T) {
	for _, raw := range []string{`{"session_id":80}`, `{"session_id":80,"identity":null}`} {
		decl := decodeTestAny(t, raw)
		ident := decodeDeclareSession([]byte(raw), decl).ident
		if ident.Name != "" || ident.Handle != "" || ident.Machine != "" {
			t.Fatalf("raw %s: identity rebuilt: %+v", raw, ident)
		}
	}
}
