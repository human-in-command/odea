package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// `agora passerelle <fil>` — list, create, revoke, redo.
func TestGateway(t *testing.T) {
	alive := pyjson.O("id", int64(3), "name", "Jean", "state", "to_activate",
		"expires_on", "2026-11-21T10:00:00Z", "code", "agp-abc", "link", "https://x/passerelle#agp-abc",
		"doc", "# Passerelle Odea")
	for _, c := range []struct {
		name, method, path string
		a                  A
		rep                *pyjson.Object
		contains           []string
	}{
		{"lister", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			pyjson.O("gateways", []any{alive}),
			[]string{"#3 Jean (guest) · code to share · until 2026-11-21 10:00 UTC", "code: agp-abc", "--doc"}},
		{"lister-read-up-to", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			pyjson.O("gateways", []any{pyjson.O("id", int64(3), "name", "Guest", "state", "active",
				"expires_on", "2026-11-21T10:00:00Z", "history_scope", "all", "read_up_to", int64(456))}),
			[]string{"#3 Guest (guest) · joined · until 2026-11-21 10:00 UTC · reads full history · read up to #456"}},
		{"vide", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			pyjson.O("gateways", []any{}), []string{"no gateway", "--create"}},
		{"doc", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "doc": grammar.Int64(3)},
			pyjson.O("gateways", []any{alive}), []string{"# Passerelle Odea"}},
		{"creer-292", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean")},
			pyjson.O("id", int64(3), "name", "Jean", "state", "to_activate", "expires_on", "2026-11-21T10:00:00Z",
				"code", "agp-abc", "link", "https://x/passerelle#agp-abc", "doc", "# Passerelle Odea",
				"to_send", "Code : agp-abc\nhttps://x/passerelle/doc"),
			[]string{"to send", "https://x/passerelle/doc", "--doc 3"}},
		{"creer", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean"), "duration": grammar.Int64(4)},
			alive, []string{"ok gateway created", "link: https://x/passerelle#agp-abc", "# Passerelle Odea"}},
		{"proposition", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean"), "duration": grammar.Int64(168)},
			pyjson.O("id", int64(7), "name", "Jean", "state", "pending_approval", "duration_h", int64(168),
				"history_scope", "all", "message", "Gateway \"Jean\" is waiting for operator approval."),
			[]string{"ok gateway proposed", "#7 Jean (guest) · pending approval · 168h", "reads full history", "waiting for operator approval"}},
		{"revoquer", "POST", "/api/v3/threads/12/gateways/3/revoke", A{"thread": grammar.Int64(12), "revoke": grammar.Int64(3)},
			pyjson.O("id", int64(3), "name", "Jean", "state", "revoked", "expires_on", "2026-11-21T10:00:00Z"),
			[]string{"ok revoked", "revoked"}},
		{"revoke-proposal", "POST", "/api/v3/threads/12/gateways/3/revoke", A{"thread": grammar.Int64(12), "revoke": grammar.Int64(3)},
			pyjson.O("id", int64(10), "action", "revoke", "name", "Guest", "state", "pending_approval",
				"message", "Gateway \"Guest\" revocation is waiting for operator approval."),
			[]string{"ok gateway revocation proposed", "#10 Guest (guest) · revoke · pending approval", "waiting for operator approval"}},
		{"rearmer", "POST", "/api/v3/threads/12/gateways/3/rearm", A{"thread": grammar.Int64(12), "rearm": grammar.Int64(3)},
			alive, []string{"ok new code", "agp-abc"}},
		{"rearm-proposal", "POST", "/api/v3/threads/12/gateways/3/rearm", A{"thread": grammar.Int64(12), "rearm": grammar.Int64(3), "duration": grammar.Int64(72), "history": grammar.Str("all")},
			pyjson.O("id", int64(8), "action", "rearm", "name", "Guest", "state", "pending_approval", "duration_h", int64(72),
				"history_scope", "all", "message", "Gateway \"Guest\" rearm (72h) is waiting for operator approval."),
			[]string{"ok gateway rearm proposed", "#8 Guest (guest) · rearm · pending approval · 72h", "reads full history"}},
		{"extend-proposal", "POST", "/api/v3/threads/12/gateways/3/extend", A{"thread": grammar.Int64(12), "extend": grammar.Int64(3), "duration": grammar.Int64(48)},
			pyjson.O("id", int64(9), "action", "extend", "name", "Guest", "state", "pending_approval", "duration_h", int64(48),
				"history_scope", "all", "message", "Gateway \"Guest\" extension (48h) is waiting for operator approval."),
			[]string{"ok gateway extension proposed", "#9 Guest (guest) · extend · pending approval · 48h"}},
		{"create-mode-and-extended-duration", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Monitor"), "duration": grammar.Int64(8760), "mode": grammar.Str("read_ask")},
			pyjson.O("id", int64(11), "name", "Monitor", "state", "to_activate", "permissions", "read_ask",
				"expires_on", "2027-12-07T10:00:00Z", "code", "agp-xyz", "link", "https://x/guest#agp-xyz",
				"to_send", "https://x/guest#agp-xyz\nCode: agp-xyz"),
			[]string{"ok gateway created", "#11 Monitor (guest) · code to share · until 2027-12-07 10:00 UTC · read_ask", "code: agp-xyz"}},
		{"extend-extended-duration", "POST", "/api/v3/threads/12/gateways/11/extend", A{"thread": grammar.Int64(12), "extend": grammar.Int64(11), "duration": grammar.Int64(2160)},
			pyjson.O("id", int64(11), "name", "Monitor", "state", "active", "permissions", "read_only",
				"expires_on", "2027-03-07T10:00:00Z"),
			[]string{"ok access extended", "#11 Monitor (guest) · joined · until 2027-03-07 10:00 UTC · read_only"}},
		{"list-with-permissions", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			pyjson.O("gateways", []any{pyjson.O("id", int64(11), "name", "Monitor", "state", "active", "permissions", "write_only",
				"expires_on", "2027-12-07T10:00:00Z", "history_scope", "since_creation")}),
			[]string{"#11 Monitor (guest) · joined · until 2027-12-07 10:00 UTC · write_only · reads since joining"}},
	} {
		g, seenSet := fakeOperations(c.rep, nil)
		output, err := Table["gateway"](g, c.a, nil)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		for _, x := range c.contains {
			if !strings.Contains(output.Text, x) {
				t.Errorf("%s : %q sans %q", c.name, output.Text, x)
			}
		}
		if len(*seenSet) != 1 || (*seenSet)[0].method != c.method || (*seenSet)[0].path != c.path {
			t.Errorf("%s : appels %+v", c.name, *seenSet)
		}
		if c.name == "create-mode-and-extended-duration" {
			body := pyjson.Obj((*seenSet)[0].body)
			if pyjson.Str(body.Get("permissions")) != "read_ask" {
				t.Errorf("expected permissions=read_ask in POST body, got %v", body)
			}
			dur := pyjson.Str(body.Get("duration_h"))
			if dur == "None" {
				dur = pyjson.Str(body.Get("duree_h"))
			}
			if dur != "8760" {
				t.Errorf("expected duration_h=8760 in POST body, got %v", body)
			}
		}
		if c.name == "extend-extended-duration" {
			body := pyjson.Obj((*seenSet)[0].body)
			dur := pyjson.Str(body.Get("duration_h"))
			if dur == "None" {
				dur = pyjson.Str(body.Get("duree_h"))
			}
			if dur != "2160" {
				t.Errorf("expected duration_h=2160 in POST body, got %v", body)
			}
		}
	}
}
