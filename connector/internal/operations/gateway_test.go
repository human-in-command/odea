package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// `agora passerelle <fil>` — list, create, revoke, redo.
func TestGateway(t *testing.T) {
	alive := v3fake.Gateway(3, "Jean", apiv3.GatewayStateToActivate, "2026-11-21T10:00:00Z")
	alive.Code = apiv3.OptValue("agp-abc")
	alive.Link = apiv3.OptValue("https://x/passerelle#agp-abc")
	alive.Doc = apiv3.OptValue("# Passerelle Odea")

	readUpTo := int64(456)
	guestRead := v3fake.Gateway(3, "Guest", apiv3.GatewayStateActive, "2026-11-21T10:00:00Z")
	guestRead.HistoryScope = apiv3.GatewayHistoryScopeAll
	guestRead.ReadUpTo = &readUpTo

	created := v3fake.Gateway(3, "Jean", apiv3.GatewayStateToActivate, "2026-11-21T10:00:00Z")
	created.Code = apiv3.OptValue("agp-abc")
	created.Link = apiv3.OptValue("https://x/passerelle#agp-abc")
	created.Doc = apiv3.OptValue("# Passerelle Odea")
	created.ToSend = apiv3.OptValue("Code : agp-abc\nhttps://x/passerelle/doc")

	proposed := v3fake.GatewayProposal(7, "", "Jean", apiv3.GatewayProposalWirePending,
		"Gateway \"Jean\" is waiting for operator approval.")
	proposed.DurationH = 168
	proposed.HistoryScope = apiv3.GatewayHistoryScopeAll

	revoked := v3fake.Gateway(3, "Jean", apiv3.GatewayStateRevoked, "2026-11-21T10:00:00Z")

	revokeProposal := v3fake.GatewayProposal(10, apiv3.GatewayProposalActionRevoke, "Guest", apiv3.GatewayProposalWirePending,
		"Gateway \"Guest\" revocation is waiting for operator approval.")

	rearmProposal := v3fake.GatewayProposal(8, apiv3.GatewayProposalActionRearm, "Guest", apiv3.GatewayProposalWirePending,
		"Gateway \"Guest\" rearm (72h) is waiting for operator approval.")
	rearmProposal.DurationH = 72
	rearmProposal.HistoryScope = apiv3.GatewayHistoryScopeAll

	extendProposal := v3fake.GatewayProposal(9, apiv3.GatewayProposalActionExtend, "Guest", apiv3.GatewayProposalWirePending,
		"Gateway \"Guest\" extension (48h) is waiting for operator approval.")
	extendProposal.DurationH = 48
	extendProposal.HistoryScope = apiv3.GatewayHistoryScopeAll

	monitorToSend := v3fake.Gateway(11, "Monitor", apiv3.GatewayStateToActivate, "2027-12-07T10:00:00Z")
	monitorToSend.Permissions = apiv3.GatewayPermissionReadAsk
	monitorToSend.Code = apiv3.OptValue("agp-xyz")
	monitorToSend.Link = apiv3.OptValue("https://x/guest#agp-xyz")
	monitorToSend.ToSend = apiv3.OptValue("https://x/guest#agp-xyz\nCode: agp-xyz")

	monitorExtended := v3fake.Gateway(11, "Monitor", apiv3.GatewayStateActive, "2027-03-07T10:00:00Z")
	monitorExtended.Permissions = apiv3.GatewayPermissionReadOnly

	monitorWrite := v3fake.Gateway(11, "Monitor", apiv3.GatewayStateActive, "2027-12-07T10:00:00Z")
	monitorWrite.Permissions = apiv3.GatewayPermissionWriteOnly
	monitorWrite.HistoryScope = apiv3.GatewayHistoryScopeSinceCreation

	for _, c := range []struct {
		name, method, path string
		a                  A
		rep                any
		contains           []string
	}{
		{"lister", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			v3fake.GatewayList(alive),
			[]string{"#3 Jean (guest) · code to share · until 2026-11-21 10:00 UTC", "code: agp-abc", "--doc"}},
		{"lister-read-up-to", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			v3fake.GatewayList(guestRead),
			[]string{"#3 Guest (guest) · joined · until 2026-11-21 10:00 UTC · reads full history · read up to #456"}},
		{"vide", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			v3fake.GatewayList(), []string{"no gateway", "--create"}},
		{"doc", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "doc": grammar.Int64(3)},
			v3fake.GatewayList(alive), []string{"# Passerelle Odea"}},
		{"creer-292", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean")},
			created,
			[]string{"to send", "https://x/passerelle/doc", "--doc 3"}},
		{"creer", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean"), "duration": grammar.Int64(4)},
			alive, []string{"ok gateway created", "link: https://x/passerelle#agp-abc", "# Passerelle Odea"}},
		{"proposition", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Jean"), "duration": grammar.Int64(168)},
			proposed,
			[]string{"ok gateway proposed", "#7 Jean (guest) · pending approval · 168h", "reads full history", "waiting for operator approval"}},
		{"revoquer", "POST", "/api/v3/threads/12/gateways/3/revoke", A{"thread": grammar.Int64(12), "revoke": grammar.Int64(3)},
			revoked,
			[]string{"ok revoked", "revoked"}},
		{"revoke-proposal", "POST", "/api/v3/threads/12/gateways/3/revoke", A{"thread": grammar.Int64(12), "revoke": grammar.Int64(3)},
			revokeProposal,
			[]string{"ok gateway revocation proposed", "#10 Guest (guest) · revoke · pending approval", "waiting for operator approval"}},
		{"rearmer", "POST", "/api/v3/threads/12/gateways/3/rearm", A{"thread": grammar.Int64(12), "rearm": grammar.Int64(3)},
			alive, []string{"ok new code", "agp-abc"}},
		{"rearm-proposal", "POST", "/api/v3/threads/12/gateways/3/rearm", A{"thread": grammar.Int64(12), "rearm": grammar.Int64(3), "duration": grammar.Int64(72), "history": grammar.Str("all")},
			rearmProposal,
			[]string{"ok gateway rearm proposed", "#8 Guest (guest) · rearm · pending approval · 72h", "reads full history"}},
		{"extend-proposal", "POST", "/api/v3/threads/12/gateways/3/extend", A{"thread": grammar.Int64(12), "extend": grammar.Int64(3), "duration": grammar.Int64(48)},
			extendProposal,
			[]string{"ok gateway extension proposed", "#9 Guest (guest) · extend · pending approval · 48h"}},
		{"create-mode-and-extended-duration", "POST", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12), "create": grammar.Str("Monitor"), "duration": grammar.Int64(8760), "mode": grammar.Str("read_ask")},
			monitorToSend,
			[]string{"ok gateway created", "#11 Monitor (guest) · code to share · until 2027-12-07 10:00 UTC · read_ask", "code: agp-xyz"}},
		{"extend-extended-duration", "POST", "/api/v3/threads/12/gateways/11/extend", A{"thread": grammar.Int64(12), "extend": grammar.Int64(11), "duration": grammar.Int64(2160)},
			monitorExtended,
			[]string{"ok access extended", "#11 Monitor (guest) · joined · until 2027-03-07 10:00 UTC · read_only"}},
		{"list-with-permissions", "GET", "/api/v3/threads/12/gateways", A{"thread": grammar.Int64(12)},
			v3fake.GatewayList(monitorWrite),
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
