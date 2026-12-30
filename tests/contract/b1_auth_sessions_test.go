package contract_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestB1AuthAndSessions(t *testing.T) {
	c := newContractClient(t)

	t.Run("Health", func(t *testing.T) {
		resp := c.do(t, http.MethodGet, "/api/v3/health", authNone())
		resp.RequireStatus(t, http.StatusOK)
		m := resp.JSONMap(t)
		if status, ok := m["status"].(string); !ok || status == "" {
			t.Fatalf("GET /api/v3/health: expected non-empty status, got %v", m)
		}
	})

	t.Run("Refusals401_403_404", func(t *testing.T) {
		rNoToken := c.do(t, http.MethodGet, "/api/v3/threads", authNone())
		rNoToken.RequireErrorEnvelope(t, http.StatusUnauthorized, "")

		rBadToken := c.do(t, http.MethodGet, "/api/v3/threads",
			withHeader("X-Odea-Token", "agora2-invalid-contract-token-000000"),
		)
		rBadToken.RequireErrorEnvelope(t, http.StatusUnauthorized, "")

		rForbidden := c.do(t, http.MethodGet, "/api/v3/admin/machines", c.authMachine())
		rForbidden.RequireErrorEnvelope(t, http.StatusForbidden, "")

		rUnknownRoute := c.do(t, http.MethodGet, "/api/v3/nonexistent-contract-route", c.authMachine())
		rUnknownRoute.RequireErrorEnvelope(t, http.StatusNotFound, "")

		sess := c.declareSession(t, "gemini", uniqueName("b1-refusal"), "agora", "contract-tester")
		rUnknownThread := c.do(t, http.MethodGet, "/api/v3/threads/9999999", c.authSession(sess.IDStr))
		rUnknownThread.RequireErrorEnvelope(t, http.StatusNotFound, "")
	})

	t.Run("SessionLifecycleWelcomeListCapabilitiesMachines", func(t *testing.T) {
		name := uniqueName("b1-agent")
		sess := c.declareSession(t, "gemini", name, "agora", "contract-b1")
		if sess.ID <= 0 {
			t.Fatalf("expected positive session ID, got %d", sess.ID)
		}
		if sess.ShortCode == "" {
			t.Fatalf("expected non-empty short_code for declared session %d", sess.ID)
		}

		rWelcome := c.do(t, http.MethodGet, fmt.Sprintf("/api/v3/sessions/%d/welcome", sess.ID),
			c.authSession(sess.IDStr),
		)
		rWelcome.RequireStatus(t, http.StatusOK)
		if !strings.Contains(string(rWelcome.Body), sess.ShortCode) && len(rWelcome.Body) == 0 {
			t.Fatalf("GET /api/v3/sessions/%d/welcome: empty welcome payload", sess.ID)
		}

		rConnSessions := c.do(t, http.MethodGet, "/api/v3/connector/sessions", c.authMachine())
		rConnSessions.RequireStatus(t, http.StatusOK)
		connMap := rConnSessions.JSONMap(t)
		connItems := mustSlice(t, connMap, "sessions")
		foundInConn := false
		for _, raw := range connItems {
			item, ok := raw.(map[string]any)
			if ok && int64(item["session_id"].(float64)) == sess.ID {
				foundInConn = true
				break
			}
		}
		if !foundInConn {
			t.Fatalf("declared session %d not found in GET /api/v3/connector/sessions", sess.ID)
		}

		rUISessions := c.do(t, http.MethodGet, "/api/v3/ui/sessions", c.authOperator(t))
		rUISessions.RequireStatus(t, http.StatusOK)
		uiMap := rUISessions.JSONMap(t)
		uiItems, ok := uiMap["items"].([]any)
		if !ok {
			uiItems = mustSlice(t, uiMap, "sessions")
		}
		foundInUI := false
		for _, raw := range uiItems {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if idVal, ok := item["session_id"].(float64); ok && int64(idVal) == sess.ID {
				foundInUI = true
				break
			}
			if idVal, ok := item["id"].(float64); ok && int64(idVal) == sess.ID {
				foundInUI = true
				break
			}
		}
		if !foundInUI {
			t.Fatalf("declared session %d not found in GET /api/v3/ui/sessions; body = %s", sess.ID, string(rUISessions.Body))
		}

		rCap := c.do(t, http.MethodGet, "/api/v3/capabilities", c.authMachine())
		rCap.RequireStatus(t, http.StatusOK)
		capMap := rCap.JSONMap(t)
		if len(capMap) == 0 {
			t.Fatalf("GET /api/v3/capabilities: expected non-empty JSON object")
		}

		rMachines := c.do(t, http.MethodGet, "/api/v3/machines", c.authSession(sess.IDStr))
		rMachines.RequireStatus(t, http.StatusOK)
		mMap := rMachines.JSONMap(t)
		mItems := mustSlice(t, mMap, "machines")
		foundMachine := false
		for _, raw := range mItems {
			item, ok := raw.(map[string]any)
			if ok {
				if mName, _ := item["machine"].(string); mName == c.machine {
					foundMachine = true
					break
				}
			}
		}
		if !foundMachine {
			t.Fatalf("enrolled machine %q not found in GET /api/v3/machines", c.machine)
		}
	})
}
