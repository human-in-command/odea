package launch_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestBothThreadLaunchRoutesConfirmAnUnknownMajorPG17(t *testing.T) {
	harness := testserver.SetupLot1APGHarness(t)
	installation := func(tool, provider string) map[string]any {
		return map[string]any{
			"tool": tool, "provider": provider, "account_key": provider + ":plan",
			"version": "99.0.0", "version_major": "99", "untested_major": true,
			"capabilities": map[string]any{"state": "confirmed"},
		}
	}
	declared := map[string]any{"installations": []map[string]any{
		installation("claude-code", "anthropic"), installation("codex", "openai"),
	}}
	resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPut, "/api/v3/connector/installations", declared, harness.MachHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/threads", map[string]any{"subject": "Majors"}, harness.OpHeaders)
	testhttp.AssertHTTPCode(t, resp, raw, http.StatusCreated, "")
	var thread struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &thread); err != nil {
		t.Fatal(err)
	}

	for route, tool := range map[string]string{"launch": "claude-code", "sessions": "codex"} {
		path := fmt.Sprintf("/api/v3/threads/%d/%s", thread.ID, route)
		body := map[string]any{"machine": "workstation", "tool": tool, "role": "worker " + route}
		resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, path, body, harness.OpHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusConflict, apiv3.CodeUntestedMajorVersion)
		body["confirm_untested_version"] = true
		resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, path, body, harness.OpHeaders)
		testhttp.AssertHTTPCode(t, resp, raw, http.StatusCreated, "")
	}
}
