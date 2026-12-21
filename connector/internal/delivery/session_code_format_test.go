package delivery

import (
	"strings"
	"testing"
)

func TestNormalizeAndFormatForSessionCode(t *testing.T) {
	m, err := Normalize([]byte(`{
		"kind": "message",
		"cursor": "10.0",
		"message": {
			"id": 42,
			"thread": {"id": 7, "subject": "Sync"},
			"author": {
				"handle": "agent@machine",
				"session_code": "fw2u2",
				"session_role": "Architect"
			},
			"content": "hello",
			"created_at": "2026-10-01T10:00:00Z"
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Code != "fw2u2" {
		t.Fatalf("Normalize().Code = %q, want %q", m.Code, "fw2u2")
	}

	got := FormatFor(m, true, false, "commande", false)
	wantHead := `[Odea "Sync" (thread 7) · msg 42] agent@machine#fw2u2 "Architect"`
	if !strings.HasPrefix(got, wantHead+"\nhello") {
		t.Errorf("FormatFor(code+role) =\n%s\nwant prefix:\n%s", got, wantHead+"\nhello")
	}

	m.Role = ""
	gotNoRole := FormatFor(m, false, false, "commande", false)
	wantNoRole := "[Odea thread 7 · msg 42] agent@machine#fw2u2\nhello"
	if gotNoRole != wantNoRole {
		t.Errorf("FormatFor(code only) = %q, want %q", gotNoRole, wantNoRole)
	}

	m.Code = ""
	m.Author = "human@odea"
	gotHuman := FormatFor(m, false, false, "commande", false)
	wantHuman := "[Odea thread 7 · msg 42] human@odea\nhello"
	if gotHuman != wantHuman {
		t.Errorf("FormatFor(no code) = %q, want %q", gotHuman, wantHuman)
	}
}

func TestLineForSessionCode(t *testing.T) {
	boolPtr := func(b bool) *bool { return &b }
	cases := []struct {
		name    string
		purpose *MessagePurpose
		want    string
	}{
		{
			name: "handle with session_code and session_name",
			purpose: &MessagePurpose{
				Handle:      "agent@machine",
				SessionCode: "fw2u2",
				SessionName: "Architect",
				ForMe:       boolPtr(false),
			},
			want: ` · for "Architect" (agent@machine#fw2u2), not for you`,
		},
		{
			name: "handle with session_code only",
			purpose: &MessagePurpose{
				Handle:      "agent@machine",
				SessionCode: "fw2u2",
			},
			want: " · for agent@machine#fw2u2",
		},
		{
			name: "handle without session_code",
			purpose: &MessagePurpose{
				Handle:      "agent@machine",
				SessionName: "Architect",
			},
			want: ` · for "Architect" (agent@machine)`,
		},
		{
			name: "for_me true",
			purpose: &MessagePurpose{
				ForMe:       boolPtr(true),
				Handle:      "agent@machine",
				SessionCode: "fw2u2",
			},
			want: " · for you",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LineFor(tc.purpose); got != tc.want {
				t.Errorf("LineFor() = %q, want %q", got, tc.want)
			}
		})
	}
}
