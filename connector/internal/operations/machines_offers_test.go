package operations

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestOffersText(t *testing.T) {
	now := time.Date(2026, 12, 22, 22, 0, 0, 0, time.UTC)
	cpu, mean, count, two := 12.0, 9.0, 16, 2
	used, total := int64(8*gibibyte), int64(32*gibibyte)
	able := apiv3.LaunchOffer{
		Machine: "alpha", SessionsAtWork: &two, Tools: []string{"claude-code", "codex"}, Project: apiv3.LaunchProjectApproved,
		Load: &apiv3.MachineLoad{
			State:   apiv3.MachineLoadFresh,
			Minute:  "2026-12-22T21:59:00Z",
			Last:    &apiv3.MachineLoadMinute{CPUPercent: &cpu, CPUCount: &count, MemoryUsedBytes: &used, MemoryTotalBytes: &total},
			Mean10m: &apiv3.MachineLoadMean{CPUPercent: &mean},
		},
	}
	unable := apiv3.LaunchOffer{
		Machine: "beta", Project: apiv3.LaunchProjectAbsent,
		Missing: []apiv3.LaunchMissing{{Code: apiv3.LaunchMissingOffline}, {Code: apiv3.LaunchMissingProjectAbsent}},
		Load:    &apiv3.MachineLoad{State: apiv3.MachineLoadStale, Minute: "2026-12-22T21:00:00Z"},
	}
	newer := apiv3.LaunchOffer{
		Machine: "gamma", Project: apiv3.LaunchProjectApproved,
		Missing: []apiv3.LaunchMissing{{Code: "tool_consent_required", Why: "Waiting for the owner."}},
	}
	const command = "odea spawn 3 --machine <machine> --role Helper"

	cases := []struct {
		name string
		resp apiv3.LaunchOffersResponse
		want []string
		not  []string
	}{
		{"able, unable and a code from a newer server", apiv3.LaunchOffersResponse{Offers: []apiv3.LaunchOffer{able, unable, newer}}, []string{
			"nothing launched",
			"alpha — ready · cpu 12 % (10 min 9 %) · 16 cpus · 24.0 GiB free · 2 session(s) at work · tools: claude-code, codex · project approved\n",
			"beta — cannot take it: not connected; project absent · load unknown (last measured 60 min ago) · sessions at work unknown · tools: none · project absent\n",
			"gamma — cannot take it: tool_consent_required (Waiting for the owner.) · load unknown",
			command,
		}, []string{"own machine only", "0 %"}},
		{"one machine only", apiv3.LaunchOffersResponse{Offers: []apiv3.LaunchOffer{able}, OwnMachineOnly: true},
			[]string{"alpha — ready", "Your session launches on its own machine only.", command}, nil},
		{"none", apiv3.LaunchOffersResponse{}, []string{"nothing launched", "no machine you can launch on"}, []string{command}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := offersText(&c.resp, command, now)
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in:\n%s", want, got)
				}
			}
			for _, not := range c.not {
				if strings.Contains(got, not) {
					t.Errorf("unexpected %q in:\n%s", not, got)
				}
			}
		})
	}
}

func TestSpawnWithoutMachineLaunchesNothing(t *testing.T) {
	sv, seen := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
		return jsonResp(200, map[string]any{"offers": []any{map[string]any{
			"machine": "alpha", "tools": []any{"codex"}, "project": "approved", "missing": []any{},
		}}, "own_machine_only": false})
	})
	brief := "Do this."
	r := runCLI(t, sv, []string{"spawn", "42", "--project", "my app", "--role", "Lot 4", "--level", "standard"}, &brief)
	out := r.Get("output")
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.USAGE {
		t.Fatalf("code %d: %s", code, out)
	}
	for _, want := range []string{
		"odea spawn 42 --machine <machine> --project 'my app' --role 'Lot 4' --level standard",
		"your brief was not kept",
	} {
		if !strings.Contains(out.(string), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if len(*seen) != 1 || (*seen)[0].Method != "GET" || (*seen)[0].Path != "/api/v3/sessions/spawn/offers" {
		t.Fatalf("calls: %+v", *seen)
	}
}

// A server without the route answers the router's plain 404.
func TestSpawnWithoutMachineOnAnOlderServer(t *testing.T) {
	sv, _ := mockService(t, func(recordedHTTP, *http.Request) *http.Response {
		resp := jsonResp(404, nil)
		resp.Body = io.NopCloser(strings.NewReader("404 page not found\n"))
		return resp
	})
	r := runCLI(t, sv, []string{"spawn", "42", "--project", "app", "--role", "Lot"}, nil)
	out, _ := r.Get("output").(string)
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.USAGE || !strings.Contains(out, "--machine") {
		t.Fatalf("code %d: %s", code, out)
	}
}
