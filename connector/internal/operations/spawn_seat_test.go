package operations

import (
	"net/http"
	"strings"
	"testing"
)

func TestSpawnNamesTheSeat(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		seat map[string]any
		sent bool
		want string
	}{
		{"held", []string{"--seat", "desk"}, map[string]any{"held": "desk", "counts_for": "desk"}, true, `it will hold the seat "desk"`},
		{"not reachable", []string{"--seat", "desk"}, map[string]any{"held": "", "counts_for": "lead"}, true, `"desk" is not a seat you can launch into`},
		{"level not known", []string{"--seat", "desk"}, map[string]any{"held": "", "counts_for": "lead", "level_unknown": true}, true, `it will hold no seat: its level is not known, and the seat "desk" limits levels; it counts for the seat "lead"`},
		{"none named", nil, map[string]any{"held": "", "counts_for": "lead"}, false, `it counts for the seat "lead"`},
		{"launcher without a seat", []string{"--seat", "desk"}, nil, true, "--seat had no effect"},
		{"no structure", nil, nil, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, seen := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
				answer := map[string]any{"id": 7, "state": "requested"}
				if tc.seat != nil {
					answer["seat"] = tc.seat
				}
				return jsonResp(200, answer)
			})
			argv := append([]string{"spawn", "42", "--machine", "alpha", "--project", "app", "--role", "Lot", "--level", "standard"}, tc.argv...)
			out, _ := runCLI(t, service, argv, nil).Get("output").(string)
			if len(*seen) != 1 || strings.Contains(string((*seen)[0].RawBody), `"seat":"desk"`) != tc.sent {
				t.Fatalf("calls: %+v", *seen)
			}
			wantPath := "/api/v3/threads/42/sessions"
			if tc.sent {
				wantPath = "/api/v3/sessions/spawn"
			}
			if call := (*seen)[0]; call.Path != wantPath || strings.Contains(string(call.RawBody), `"thread_id":42`) != tc.sent {
				t.Errorf("launched through %s with %s", call.Path, call.RawBody)
			}
			if !strings.Contains(out, tc.want) || (tc.want == "" && strings.Contains(out, "seat")) {
				t.Errorf("want %q in:\n%s", tc.want, out)
			}
		})
	}
}

func TestSpawnAgainKeepsTheSeat(t *testing.T) {
	service, _ := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
		return jsonResp(200, map[string]any{"offers": []any{map[string]any{
			"machine": "alpha", "tools": []any{"codex"}, "project": "approved", "missing": []any{},
		}}})
	})
	out, _ := runCLI(t, service, []string{"spawn", "42", "--project", "app", "--role", "Lot", "--seat", "desk"}, nil).Get("output").(string)
	if !strings.Contains(out, "--seat desk") {
		t.Errorf("--seat lost in: %s", out)
	}
}
