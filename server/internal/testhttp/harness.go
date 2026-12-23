package testhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type Lot1aPGHarness struct {
	Pool        *pgxpool.Pool
	Clk         *MutableClock
	Srv         *httptest.Server
	OpHeaders   map[string]string
	MachHeaders map[string]string
	OwnerUserID int64
	MachineID   int64
}

func (h *Lot1aPGHarness) DeclareSession(t *testing.T, agentType, name, repo, cwd, role string) (int64, string) {
	t.Helper()
	resp, raw := RtJSON(t, h.Srv, http.MethodPost, "/api/v3/sessions", map[string]any{
		"agent_type": agentType,
		"name":       name,
		"repo":       repo,
		"cwd":        cwd,
		"role":       role,
		"adapter":    agentType,
		"wake_mode":  "push",
	}, h.MachHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("declare session %s status=%d body=%s", name, resp.StatusCode, string(raw))
	}
	var out struct {
		SessionID int64  `json:"session_id"`
		ID        int64  `json:"id"`
		Code      string `json:"code"`
		Session   struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		} `json:"session"`
	}
	_ = json.Unmarshal(raw, &out)
	sid := out.SessionID
	if sid == 0 {
		sid = out.ID
	}
	code := out.Code
	if sid == 0 {
		sid = out.Session.ID
		code = out.Session.Code
	}
	if sid == 0 || code == "" {
		t.Fatalf("declare session returned invalid payload: %s", string(raw))
	}
	return sid, code
}

func (h *Lot1aPGHarness) SessionHeaders(code string) map[string]string {
	return map[string]string{
		"X-Odea-Token":   h.MachHeaders["X-Odea-Token"],
		"X-Odea-Session": code,
	}
}

// HookBus runs a hook around each Subscribe, so that a test acts at a known
// point of a long poll instead of sleeping.
type HookBus struct {
	ports.EventBus
	BeforeSubscribe, AfterSubscribe atomic.Pointer[func()]
}

func (b *HookBus) Subscribe(ctx context.Context, channels ...string) (ports.Subscription, error) {
	if f := b.BeforeSubscribe.Swap(nil); f != nil {
		(*f)()
	}
	sub, err := b.EventBus.Subscribe(ctx, channels...)
	if f := b.AfterSubscribe.Swap(nil); f != nil {
		(*f)()
	}
	return sub, err
}

func AssertHTTPCode(t *testing.T, resp *http.Response, body []byte, wantStatus int, wantErrCode apiv3.RefusalCode) {
	t.Helper()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status=%d want %d; body=%s", resp.StatusCode, wantStatus, string(body))
	}
	if wantErrCode != "" {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &errBody)
		if errBody.Error != string(wantErrCode) {
			t.Fatalf("error code=%q want %q; body=%s", errBody.Error, wantErrCode, string(body))
		}
	}
}

// EnrollHarnessOwner creates the first account of a test server, then enrolls its machine.
func EnrollHarnessOwner(t *testing.T, pool *pgxpool.Pool, srv *httptest.Server, organization string) (opHeaders, machHeaders map[string]string, ownerUserID, machineID int64) {
	t.Helper()
	ctx := context.Background()
	setupResp, setupBody := RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner",
		"email":             "owner@example.test",
		"display_name":      "Owner",
		"organization_name": organization,
		"personal_code":     "owner-secret-code-1234",
	}, map[string]string{"X-Odea-Interface": "1"})
	_ = setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d body=%s", setupResp.StatusCode, string(setupBody))
	}
	var cookieHeader string
	for _, c := range setupResp.Cookies() {
		if c.Name == "__Host-odea_interface" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}
	opHeaders = map[string]string{
		"Cookie":           cookieHeader,
		"X-Odea-Interface": "1",
	}

	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'owner'`).Scan(&ownerUserID); err != nil {
		t.Fatalf("lookup owner user id: %v", err)
	}

	enrResp, enrBody := RtJSON(t, srv, http.MethodPost, "/api/v3/enroll", map[string]any{
		"machine": "workstation",
		"account": "owner",
		"kind":    "machine",
	}, nil)
	_ = enrResp.Body.Close()
	if enrResp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", enrResp.StatusCode, string(enrBody))
	}
	var enrOut struct {
		UserCode   string `json:"user_code"`
		DeviceCode string `json:"device_code"`
	}
	_ = json.Unmarshal(enrBody, &enrOut)

	appResp, appBody := RtJSON(t, srv, http.MethodPost, "/api/v3/admin/enrollments/"+enrOut.UserCode+"/approve", map[string]any{}, opHeaders)
	_ = appResp.Body.Close()
	if appResp.StatusCode != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", appResp.StatusCode, string(appBody))
	}

	tokResp, tokBody := RtJSON(t, srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{
		"device_code": enrOut.DeviceCode,
	}, nil)
	_ = tokResp.Body.Close()
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokBody, &tokOut)
	machHeaders = map[string]string{"X-Odea-Token": tokOut.Token}

	if err := pool.QueryRow(ctx, `SELECT id FROM machines WHERE owner_user_id = $1 AND name = 'workstation'`, ownerUserID).Scan(&machineID); err != nil {
		t.Fatalf("lookup machine id: %v", err)
	}

	return opHeaders, machHeaders, ownerUserID, machineID
}

func TS(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func MustStatus(t *testing.T, resp *http.Response, raw []byte, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("status=%d want %d; body=%s", resp.StatusCode, want, string(raw))
	}
}

func ErrCode(raw []byte) string {
	var e struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.Unmarshal(raw, &e)
	if e.Code != "" {
		return e.Code
	}
	return e.Error
}
