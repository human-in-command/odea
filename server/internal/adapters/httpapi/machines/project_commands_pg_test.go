package machines_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestProjectCommandsAreApprovedByTheOwnerAlone(t *testing.T) {
	harness := testserver.SetupLot1APGHarness(t)
	ctx := context.Background()
	_, code := harness.DeclareSession(t, "claude-code", "worker", "", "/srv/a", "")
	var machineID int64
	if err := harness.Pool.QueryRow(ctx, `SELECT id FROM machines WHERE name = 'workstation'`).Scan(&machineID); err != nil {
		t.Fatal(err)
	}

	report := func(command, url string) apiv3.ProjectCommandsVerdict {
		t.Helper()
		body := apiv3.ProjectCommandsReport{Projects: []apiv3.ProjectCommandsEntry{{Project: "/srv/a", Folder: "/srv/a",
			Commands: []apiv3.ProjectCommand{{Server: "tracker", Command: command, URL: url}}}}}
		resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/connector/project-commands", body, harness.MachHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
		var out apiv3.ProjectCommandsVerdicts
		if err := json.Unmarshal(raw, &out); err != nil || len(out.Verdicts) != 1 {
			t.Fatalf("verdicts = %s (%v)", raw, err)
		}
		return out.Verdicts[0]
	}
	first := report("print-key", "https://one.example")
	if first.State != apiv3.ProjectCommandsPending {
		t.Fatalf("first report = %+v", first)
	}

	waiting := func() string {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/machines", nil, harness.OpHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
		return string(raw)
	}
	if body := waiting(); !strings.Contains(body, `"pending_project_commands":1`) {
		t.Fatalf("machines before approval = %s", body)
	}

	decision := func(fingerprint string) map[string]any {
		return map[string]any{"machine_id": machineID, "folder": "/srv/a", "fingerprint": fingerprint}
	}
	const approve = "/api/v3/ui/machines/project-commands/approve"
	const withdraw = "/api/v3/ui/machines/project-commands/withdraw"
	list := fmt.Sprintf("/api/v3/ui/machines/%d/project-commands", machineID)
	for name, headers := range map[string]map[string]string{
		"machine token": harness.MachHeaders,
		"agent session": harness.SessionHeaders(code),
		"nothing":       nil,
	} {
		for _, path := range []string{approve, withdraw} {
			resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, path, decision(first.Fingerprint), headers)
			if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s by %s: status=%d body=%s", path, name, resp.StatusCode, raw)
			}
		}
		resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodGet, list, nil, headers)
		if resp.StatusCode == http.StatusOK || strings.Contains(string(raw), "print-key") {
			t.Errorf("list by %s: status=%d body=%s", name, resp.StatusCode, raw)
		}
	}

	var otherUser, theirs int64
	if err := harness.Pool.QueryRow(ctx, `INSERT INTO users (login, email, display_name) VALUES ('other-owner', 'other@example.test', 'Other') RETURNING id`).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	if err := harness.Pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'theirs', 'machine') RETURNING id`, otherUser).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, approve,
		map[string]any{"machine_id": theirs, "folder": "/srv/a", "fingerprint": first.Fingerprint}, harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusNotFound, apiv3.CodeNotFound)

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, approve, decision(strings.Repeat("0", 64)), harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusConflict, apiv3.CodeStaleVersion)
	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, approve, decision(first.Fingerprint), harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, list, nil, harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	if !strings.Contains(string(raw), "print-key") {
		t.Fatalf("owner list = %s", raw)
	}
	if body := waiting(); strings.Contains(body, "pending_project_commands") {
		t.Fatalf("machines after approval = %s", body)
	}
	if verdict := report("print-key", "https://one.example"); verdict.State != apiv3.ProjectCommandsApproved {
		t.Fatalf("after approval = %+v", verdict)
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, withdraw, decision(first.Fingerprint), harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	if verdict := report("print-key", "https://one.example"); verdict.State != apiv3.ProjectCommandsPending {
		t.Fatalf("after withdrawal = %+v", verdict)
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, approve, decision(first.Fingerprint), harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	if verdict := report("print-key", "https://two.example"); verdict.State != apiv3.ProjectCommandsChanged {
		t.Fatalf("after a url change = %+v", verdict)
	}
}
