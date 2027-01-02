package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
)

// Sealing of the cloisonned /admin console overview, without a database: the
// endpoint must answer 403 not_platform_admin to every authenticated
// non-admin, and only the platform administrator's interface session may read the overview shape.

func adminConsoleHandler() *handler {
	return &handler{deps: Deps{
		Version: "test-admin-console",
		Commit:  "testcommit",
		Clock:   ports.RealClock{},
	}}
}

func callAdminOverview(h *handler, actor *domain.Actor) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(http.MethodGet, "/api/v3/admin/overview", nil)
	if actor != nil {
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, *actor))
	}
	rec := httptest.NewRecorder()
	h.handleAdminConsoleOverview(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestAdminConsoleOverviewRejectsEveryNonAdmin(t *testing.T) {
	h := adminConsoleHandler()

	cases := []struct {
		name  string
		actor *domain.Actor
		want  int
		code  string
	}{
		{"anonymous", nil, http.StatusUnauthorized, "missing_token"},
		{"agent session", &domain.Actor{Kind: domain.ActorSession, AgentID: 9}, http.StatusForbidden, "not_operator"},
		{"plain machine", &domain.Actor{Kind: domain.ActorMachine, MachineID: 4, UserID: 7}, http.StatusForbidden, "not_operator"},
		{"operator session without platform_admin", &domain.Actor{
			Kind: domain.ActorOperator, UserID: 7, UserLogin: "owner",
		}, http.StatusForbidden, "not_platform_admin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, body := callAdminOverview(h, tc.actor)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
			if got, _ := body["error"].(string); got != tc.code {
				t.Fatalf("error = %q, want %q", got, tc.code)
			}
		})
	}
}

func TestAdminConsoleOverviewAnswersPlatformAdmins(t *testing.T) {
	h := adminConsoleHandler()
	admins := []struct {
		name  string
		actor domain.Actor
	}{
		{"platform admin operator session", domain.Actor{
			Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner", PlatformAdmin: true,
		}},
	}
	for _, tc := range admins {
		t.Run(tc.name, func(t *testing.T) {
			rec, body := callAdminOverview(h, &tc.actor)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
			}
			system, ok := body["system"].(map[string]any)
			if !ok {
				t.Fatalf("missing system object: %v", body)
			}
			for _, key := range []string{"version", "commit", "db_ok",
				"active_sessions", "active_machines", "pending_enrollments"} {
				if _, ok := system[key]; !ok {
					t.Errorf("system missing key %q: %v", key, system)
				}
			}
			for _, key := range []string{"users", "organizations", "machines"} {
				if _, ok := body[key].([]any); !ok {
					t.Errorf("missing %q array: %v", key, body)
				}
			}
		})
	}
}

func TestAdminConsoleMachineJSONWireParity(t *testing.T) {
	got, err := json.Marshal(adminConsoleMachineJSON{Name: "m1", OwnerLogin: "alice", OwnerName: "Alice", Online: false, Retired: false, LastSeenAt: nil})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"name":"m1","owner_login":"alice","owner_name":"Alice","online":false,"retired":false,"last_seen_at":null}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestAdminConsoleOverviewNamesUnknownMigrations(t *testing.T) {
	admin := &domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner", PlatformAdmin: true}
	h := adminConsoleHandler()
	_, body := callAdminOverview(h, admin)
	system, _ := body["system"].(map[string]any)
	if _, ok := system["unknown_migrations"]; ok {
		t.Fatalf("same version must not name migrations: %v", system)
	}
	h.deps.UnknownMigrations = []string{"999999_later.sql"}
	_, body = callAdminOverview(h, admin)
	system, _ = body["system"].(map[string]any)
	got, _ := system["unknown_migrations"].([]any)
	if len(got) != 1 || got[0] != "999999_later.sql" {
		t.Fatalf("unknown_migrations = %v", system["unknown_migrations"])
	}
}

type stubAdminConsoleStore struct {
	usage []domain.ContentKeyUsageCount
}

func (s stubAdminConsoleStore) GetAdminConsoleSystemStats(context.Context, time.Time) authports.AdminConsoleSystemStatsRow {
	return authports.AdminConsoleSystemStatsRow{DBOK: true}
}

func (s stubAdminConsoleStore) ListAdminConsoleUsers(context.Context) ([]authports.AdminConsoleUserRow, error) {
	return nil, nil
}

func (s stubAdminConsoleStore) ListAdminConsoleOrganizations(context.Context) ([]authports.AdminConsoleOrgRow, error) {
	return nil, nil
}

func (s stubAdminConsoleStore) ListAdminConsoleMachines(context.Context, time.Time) ([]authports.AdminConsoleMachineRow, error) {
	return nil, nil
}

func (s stubAdminConsoleStore) GetContentEncryptionUsage(context.Context) ([]domain.ContentKeyUsageCount, error) {
	return s.usage, nil
}

func TestAdminConsoleOverviewIncludesEncryptionStatus(t *testing.T) {
	keyV2 := "v2"
	clk := ports.NewFakeClock(time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC))
	authSvc := authapp.NewService(nil, authapp.Stores{
		Console: stubAdminConsoleStore{
			usage: []domain.ContentKeyUsageCount{
				{Table: "messages", KeyID: &keyV2, Count: 5},
			},
		},
	}, clk)
	authSvc.SetContentEncryptionConfig(
		domain.ContentEncryptionOn,
		domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting,
		"v2",
		[]string{"v1"},
	)
	consoleHandler := &handler{deps: Deps{
		Version: "1.3.0",
		Commit:  "abc1234",
		Clock:   clk,
		Auth:    authSvc,
	}}
	admin := &domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner", PlatformAdmin: true}
	rec, body := callAdminOverview(consoleHandler, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	enc, ok := body["encryption"].(map[string]any)
	if !ok {
		t.Fatalf("missing encryption payload: %v", body)
	}
	if enc["mode"] != "on" || enc["state"] != "encrypted" || enc["active_key_id"] != "v2" {
		t.Fatalf("unexpected encryption payload: %v", enc)
	}
	if enc["former_key_removal"] != "safe" || enc["can_remove_former_keys"] != true {
		t.Fatalf("expected safe former key removal: %v", enc)
	}
	formerKeys, ok := enc["former_keys"].([]any)
	if !ok || len(formerKeys) != 1 {
		t.Fatalf("unexpected former_keys: %v", enc["former_keys"])
	}
}

func TestAdminConsoleOverviewReportsMissingSettings(t *testing.T) {
	admin := &domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner", PlatformAdmin: true}

	consoleHandler := adminConsoleHandler()
	_, body := callAdminOverview(consoleHandler, admin)
	system, _ := body["system"].(map[string]any)
	got, _ := system["missing_settings"].([]any)
	want := []string{"public_url", "passkey_rp_id", "timezone", "secret_key"}
	if len(got) != len(want) {
		t.Fatalf("missing_settings = %v, want %v", system["missing_settings"], want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("missing_settings[%d] = %v, want %q", i, got[i], w)
		}
	}

	consoleHandler.deps.PublicURL = "https://odea.example.com"
	consoleHandler.deps.PasskeyRPID = "odea.example.com"
	consoleHandler.deps.TimezoneExplicit = true
	consoleHandler.deps.SecretKeyState = domain.ContentKeyLasting
	_, body = callAdminOverview(consoleHandler, admin)
	system, _ = body["system"].(map[string]any)
	if _, ok := system["missing_settings"]; ok {
		t.Fatalf("complete settings must omit missing_settings: %v", system)
	}
}
