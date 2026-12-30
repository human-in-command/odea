package operations

import (
	"net/http"
	"strings"
	"testing"
)

func TestSpawnSendsTheAskedAccount(t *testing.T) {
	schema := `{"type":"object","required":["a"],"properties":{"a":{"type":"string"}}}`
	cases := []struct {
		name, path string
		argv       []string
	}{
		{"existing thread", "/api/v3/threads/42/sessions", []string{"spawn", "42"}},
		{"new thread", "/api/v3/sessions/launch", []string{"spawn", "--new-thread", "Subject"}},
		{"output schema", "/api/v3/sessions/spawn", []string{"spawn", "42", "--output-schema", schema}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sv, seen := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
				return jsonResp(200, map[string]any{"id": 7, "state": "requested"})
			})
			argv := append(c.argv, "--machine", "alpha", "--project", "app", "--role", "Lot",
				"--level", "standard", "--account", "661902")
			runCLI(t, sv, argv, nil)
			if len(*seen) != 1 || (*seen)[0].Path != c.path {
				t.Fatalf("calls: %+v", *seen)
			}
			if body := string((*seen)[0].RawBody); !strings.Contains(body, `"tool_account_id":661902`) {
				t.Errorf("body: %s", body)
			}
		})
	}
}

func TestSpawnAgainKeepsTheAccount(t *testing.T) {
	sv, _ := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
		return jsonResp(200, map[string]any{"offers": []any{map[string]any{
			"machine": "alpha", "tools": []any{"codex"}, "project": "approved", "missing": []any{},
		}}})
	})
	r := runCLI(t, sv, []string{"spawn", "42", "--project", "app", "--role", "Lot", "--account", "661902"}, nil)
	out, _ := r.Get("output").(string)
	if !strings.Contains(out, "--account 661902") {
		t.Errorf("--account lost in: %s", out)
	}
}

func TestMachinesShowsAccountIDs(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Path != "/api/v3/machines" {
			return jsonResp(404, map[string]any{})
		}
		entry := func(machine, state string) map[string]any {
			return map[string]any{"machine": machine, "state": state, "tools": []any{"codex"}}
		}
		return jsonResp(200, map[string]any{
			"machines": []any{map[string]any{"machine": "alpha", "installations": []any{}, "sessions": []any{}}},
			"tool_accounts": []any{
				map[string]any{"id": 661902, "label": "Work key", "provider": "openai", "type": "api",
					"machines": []any{entry("alpha", "confirmed"), entry("beta", "confirmed")}},
				map[string]any{"id": 12, "label": "Old", "provider": "openai", "type": "subscription",
					"machines": []any{entry("alpha", "removed")}},
			},
		})
	})
	out, _ := runCLI(t, sv, []string{"machines"}, nil).Get("output").(string)
	const want = "  account 661902 · Work key (openai, api) · codex"
	if strings.Count(out, "  account ") != 1 || !strings.Contains(out, want) {
		t.Errorf("want %q once in:\n%s", want, out)
	}
}
