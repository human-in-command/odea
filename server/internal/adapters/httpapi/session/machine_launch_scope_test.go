package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

// Where a machine's agents launch: on their own machine, and elsewhere once its owner
// allows it in the interface. A machine token alone launches nothing.
func TestMachineLaunchScope(t *testing.T) {
	h := testserver.SetupLot1APGHarness(t) // "workstation", the first machine of its owner
	ctx := context.Background()
	laptop := testhttp.EnrollLaunchScopeMachine(t, h, "laptop")
	_, code := (&testhttp.Lot1aPGHarness{Srv: h.Srv, MachHeaders: laptop}).DeclareSession(t, "claude-code", "roamer", "", "/srv/a", "")
	session := map[string]string{"X-Odea-Token": laptop["X-Odea-Token"], "X-Odea-Session": code}
	workID, workCode := h.DeclareSession(t, "claude-code", "worker", "", "/srv/a", "")

	var laptopID int64
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM machines WHERE name = 'laptop'`).Scan(&laptopID); err != nil {
		t.Fatal(err)
	}
	rows := func() (n int64) {
		t.Helper()
		if err := h.Pool.QueryRow(ctx, `
			SELECT (SELECT COUNT(*) FROM messages) + (SELECT COUNT(*) FROM threads) + (SELECT COUNT(*) FROM actions)
			     + (SELECT COUNT(*) FROM handoffs) + (SELECT COUNT(*) FROM agents)
		`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	launch := map[string]any{"machine": "workstation", "tool": "claude-code", "level": "standard", "role": "x",
		"brief": "Do this.", "because": "test", "new_thread": map[string]any{"subject": "Work"}}
	relay := map[string]any{"reason": "relay", "handoff_note": "Do this."}
	handoff := fmt.Sprintf("/api/v3/sessions/%d/handoffs", workID)
	before := rows()
	for _, path := range []string{"/api/v3/sessions/launch", "/api/v3/sessions/spawn", "/api/v3/ui/sessions/launch"} {
		for _, token := range []map[string]string{h.MachHeaders, laptop} {
			resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, path, launch, token)
			if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s, machine token alone: status=%d body=%s", path, resp.StatusCode, raw)
			}
		}
	}
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/sessions/launch", launch, session)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusForbidden, domain.CodeLaunchElsewhere)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, handoff, relay, session)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusForbidden, domain.CodeLaunchElsewhere)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, handoff, relay, laptop)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusForbidden, apiv3.CodeForeignSession)
	if got := rows(); got != before {
		t.Fatalf("refused launches left %d rows", got-before)
	}

	// Only its owner, in the interface, changes the setting.
	scope := fmt.Sprintf("/api/v3/ui/machines/%d/launches-elsewhere", laptopID)
	open := map[string]any{"launches_elsewhere": true}
	for name, headers := range map[string]map[string]string{"its token": laptop, "its session": session,
		"another machine": h.MachHeaders, "a session elsewhere": h.SessionHeaders(workCode)} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, scope, open, headers)
		if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("setting by %s: status=%d body=%s", name, resp.StatusCode, raw)
		}
	}
	var otherUser, theirs int64
	if err := h.Pool.QueryRow(ctx, `INSERT INTO users (login, email, display_name) VALUES ('other-owner', 'other@example.test', 'Other') RETURNING id`).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	if err := h.Pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'theirs', 'machine') RETURNING id`, otherUser).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, fmt.Sprintf("/api/v3/ui/machines/%d/launches-elsewhere", theirs), open, h.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusNotFound, apiv3.CodeNotFound)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, scope, map[string]any{}, h.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusUnprocessableEntity, apiv3.CodeInvalidField)

	shown := func(headers map[string]string) any {
		t.Helper()
		_, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/machines", nil, headers)
		var out struct {
			Machines []map[string]any `json:"machines"`
		}
		_ = json.Unmarshal(raw, &out)
		for _, m := range out.Machines {
			if m["machine"] == "laptop" {
				return m["launches_elsewhere"]
			}
		}
		t.Fatalf("laptop not listed: %s", raw)
		return nil
	}
	if got := shown(h.OpHeaders); got != false {
		t.Errorf("shown to its owner = %v, want false", got)
	}
	if got := shown(laptop); got != nil {
		t.Errorf("shown to a machine = %v, want nothing", got)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, scope, open, h.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	if got := shown(h.OpHeaders); got != true {
		t.Errorf("shown once set = %v, want true", got)
	}

	// The session launches elsewhere from there on; the token alone still does not.
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/sessions/launch", launch, session)
	var out struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if out.Error == string(domain.CodeLaunchElsewhere) {
		t.Errorf("launch elsewhere once allowed: status=%d body=%s", resp.StatusCode, raw)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/sessions/launch", launch, laptop)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusForbidden, apiv3.CodeSessionRequired)
}
