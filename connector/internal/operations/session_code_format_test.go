package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestWhoCanonicalAddress(t *testing.T) {
	code, architect, worker := "fw2u2", "Architect", "Worker"
	cases := []struct {
		name  string
		ident *apiv3.RequestIdentity
		want  string
	}{
		{
			name:  "code and role",
			ident: &apiv3.RequestIdentity{Handle: "agent@machine", SessionCode: &code, SessionRole: &architect},
			want:  `agent@machine#fw2u2 "Architect"`,
		},
		{
			name:  "code without role",
			ident: &apiv3.RequestIdentity{Handle: "agent@machine", SessionCode: &code},
			want:  "agent@machine#fw2u2",
		},
		{
			name:  "human without code or role",
			ident: &apiv3.RequestIdentity{Handle: "human@odea"},
			want:  "human@odea",
		},
		{
			name:  "role without code",
			ident: &apiv3.RequestIdentity{Handle: "agent@machine", SessionRole: &worker},
			want:  `agent@machine "Worker"`,
		},
		{
			name:  "nil identity",
			ident: nil,
			want:  "Odea",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatRequestIdentity(tc.ident); got != tc.want {
				t.Errorf("formatRequestIdentity() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPulseCanonicalAddress(t *testing.T) {
	// The pulse stays a literal: it tells its items from its trees by the
	// presence of the "trees" key, which a typed reply always carries.
	payload := pyjson.O("items", []any{
		pyjson.O("handle", "agent@machine", "sessions", []any{
			pyjson.O("session_id", int64(4971), "code", "fw2u2", "role", "Architect", "state", "listening"),
			pyjson.O("session_id", int64(4972), "code", "abc12", "state", "busy"),
			pyjson.O("session_id", int64(77), "role", "Legacy", "state", "listening"),
		}),
	})
	g := NewOnes(rawOf(func(method, path string, body any) (any, error) {
		return payload, nil
	}), &local.Identification{SessionID: 1}, nil)

	out, err := g.pulse(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		`agent@machine#fw2u2 "Architect" · listening`,
		`agent@machine#abc12 · busy`,
		`agent@machine "Legacy" #77 · listening`,
	}, "\n")
	if out.Text != want {
		t.Errorf("pulse output:\ngot:\n%s\nwant:\n%s", out.Text, want)
	}
	if strings.Contains(out.Text, "#4971") || strings.Contains(out.Text, "#4972") {
		t.Errorf("pulse output leaked numeric session id when code was present:\n%s", out.Text)
	}
}

func TestWhoamiCanonicalAddress(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	listed := v3fake.Session(4971, "fw2u2", "key-4971")
	listed.Handle = "agent@machine"
	listed.AgentType = "gemini"
	sessions := v3fake.SessionList(listed)
	sv := &Service{
		API: rawAPI(func(method, path string, body any, session int64) (any, error) {
			if path == "/api/v3/connector/sessions" {
				return sessions, nil
			}
			return pyjson.O("metrics", nil, "launched", []any{
				pyjson.O("action_id", int64(900), "code", "xyz99", "role", "Worker", "declared", true),
			}), nil
		}),
		Machine: fakeMachine{},
		Grammar: gr,
	}
	rep := callHandle(t, sv, wireRequest{
		V: int64(gr.Protocol), Command: "whoami", Args: commandArgs{},
		Hints: map[string]string{"ODEA_SESSION_ID": "4971"},
	}, 0, false)
	got := pyjson.Str(rep.Get("output"))
	if !strings.Contains(got, "agent@machine#fw2u2 (session #4971, gemini)") {
		t.Errorf("whoami missing canonical handle#code:\n%s", got)
	}
	if !strings.Contains(got, `#900 "Worker" (#xyz99)`) {
		t.Errorf("whoami launchedLines missing #code:\n%s", got)
	}
}
