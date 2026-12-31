package machines_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

// The consent of a tool is given by the machine's owner in the interface, and by
// nobody else; the card follows what the connector declares.
func TestLaunchConsentIsGivenByTheOwnerAlone(t *testing.T) {
	h := testserver.SetupLot1APGHarness(t) // "workstation", the first machine of its owner
	ctx := context.Background()
	_, code := h.DeclareSession(t, "claude-code", "worker", "", "/srv/a", "")

	var machineID int64
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM machines WHERE name = 'workstation'`).Scan(&machineID); err != nil {
		t.Fatal(err)
	}
	declare := func(state apiv3.LaunchConsentState) {
		t.Helper()
		if _, err := h.Pool.Exec(ctx, `
			INSERT INTO installations (machine_id, tool, launch_consent_kind, launch_consent_state, measured_at)
			VALUES ($1, 'claude-code', $2, $3, now())
			ON CONFLICT (machine_id, tool) DO UPDATE
			SET launch_consent_kind = EXCLUDED.launch_consent_kind,
			    launch_consent_state = EXCLUDED.launch_consent_state,
			    measured_at = EXCLUDED.measured_at
		`, machineID, string(apiv3.LaunchConsentUnpromptedActions), string(state)); err != nil {
			t.Fatal(err)
		}
	}
	declare(apiv3.LaunchConsentRequired)

	consentActions := func() (n int) {
		t.Helper()
		if err := h.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM actions WHERE type = $1`, apiv3.ActionLaunchConsentGive).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	path := fmt.Sprintf("/api/v3/ui/machines/%d/consent", machineID)
	give := map[string]any{"tool": "claude-code"}
	for name, headers := range map[string]map[string]string{
		"machine token": h.MachHeaders,
		"agent session": h.SessionHeaders(code),
		"nothing":       nil,
	} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, path, give, headers)
		if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("consent by %s: status=%d body=%s", name, resp.StatusCode, raw)
		}
	}
	// Signed in, but not the owner of that machine.
	var otherUser, theirs int64
	if err := h.Pool.QueryRow(ctx, `INSERT INTO users (login, email, display_name) VALUES ('other-owner', 'other@example.test', 'Other') RETURNING id`).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	if err := h.Pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'theirs', 'machine') RETURNING id`, otherUser).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO installations (machine_id, tool, launch_consent_kind, launch_consent_state, measured_at)
		VALUES ($1, 'claude-code', 'unprompted_actions', 'required', now())
	`, theirs); err != nil {
		t.Fatal(err)
	}
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/machines/%d/consent", theirs), give, h.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusNotFound, apiv3.CodeNotFound)
	if n := consentActions(); n != 0 {
		t.Fatalf("refused consents left %d actions", n)
	}

	cards := func() []apiv3.LaunchConsentCard {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/for-you", nil, h.OpHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
		var out struct {
			LaunchConsents []apiv3.LaunchConsentCard `json:"launch_consents"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out.LaunchConsents
	}
	if got := cards(); len(got) != 1 || got[0].Tool != "claude-code" || got[0].Request != nil {
		t.Fatalf("cards = %+v, want one without a request", got)
	}

	var first, second apiv3.LaunchConsentRequest
	for _, out := range []*apiv3.LaunchConsentRequest{&first, &second} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, path, give, h.OpHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	if first.ActionID == 0 || first != second || consentActions() != 1 {
		t.Fatalf("given twice: %+v then %+v, %d actions; want one", first, second, consentActions())
	}

	// The connector of the machine takes it, and says why it could not record it.
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/connector/actions", nil, h.MachHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/result", first.ActionID),
		map[string]any{"status": "failed", "detail": "settings file is invalid"}, h.MachHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	if got := cards(); len(got) != 1 || got[0].Request == nil || got[0].Request.State != apiv3.LaunchConsentRequestFailed ||
		got[0].Request.Reason != "settings file is invalid" {
		t.Fatalf("cards after failure = %+v", got)
	}

	declare(apiv3.LaunchConsentGiven)
	if got := cards(); len(got) != 0 {
		t.Fatalf("cards once declared given = %+v, want none", got)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, path, give, h.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusNotFound, apiv3.CodeNotFound)
}
