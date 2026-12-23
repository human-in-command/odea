package testhttp

import (
	"encoding/json"
	"net/http"
	"testing"
)

// EnrollLaunchScopeMachine enrolls a machine of the harness owner and returns the headers
// of its token.
func EnrollLaunchScopeMachine(t *testing.T, h *Lot1aPGHarness, name string) map[string]string {
	t.Helper()
	var enrolled struct {
		UserCode   string `json:"user_code"`
		DeviceCode string `json:"device_code"`
	}
	resp, raw := RtJSON(t, h.Srv, http.MethodPost, "/api/v3/enroll", map[string]any{"machine": name, "account": "owner", "kind": "machine"}, nil)
	_ = resp.Body.Close()
	AssertHTTPCode(t, resp, raw, http.StatusCreated, "")
	_ = json.Unmarshal(raw, &enrolled)
	resp, raw = RtJSON(t, h.Srv, http.MethodPost, "/api/v3/admin/enrollments/"+enrolled.UserCode+"/approve", map[string]any{}, h.OpHeaders)
	_ = resp.Body.Close()
	AssertHTTPCode(t, resp, raw, http.StatusOK, "")
	var out struct {
		Token string `json:"token"`
	}
	resp, raw = RtJSON(t, h.Srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{"device_code": enrolled.DeviceCode}, nil)
	_ = resp.Body.Close()
	_ = json.Unmarshal(raw, &out)
	if out.Token == "" {
		t.Fatalf("enroll %s: no token", name)
	}
	return map[string]string{"X-Odea-Token": out.Token}
}
