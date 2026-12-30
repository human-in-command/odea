package operations

import (
	"net/url"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func fakeDirectOperations(t *testing.T, rep any, err error) (*Operations, *[]seenCall) {
	t.Helper()
	g, gErr := grammar.Embedded()
	if gErr != nil {
		t.Fatal(gErr)
	}
	var seen []seenCall
	ops := NewOnes(rawOf(func(method, path string, body any) (any, error) {
		seen = append(seen, seenCall{method: method, path: path})
		return rep, err
	}), &local.Identification{SessionID: 99, Code: "r46cf"}, g)
	return ops, &seen
}

func sampleUsagePayload() *pyjson.Object {
	return pyjson.O(
		"now", "2026-12-20T12:00:00Z",
		"filter", pyjson.O(
			"window", "24h",
			"from", "2026-12-19T12:00:00Z",
			"to", "2026-12-20T12:00:00Z",
			"slice_from", nil,
			"slice_to", nil,
			"billing_tier", "paid",
			"tool_account_id", int64(7),
			"project", "odea",
			"tool", nil,
			"level", nil,
			"metric", "calls",
			"group_by", "account",
		),
		"rhythm", pyjson.O(
			"step_s", int64(1800),
			"bar_count", int64(48),
			"bars", []any{},
			"median", pyjson.O(
				"calls", float64(42),
				"input", float64(12000),
				"cache_write", nil,
				"cache_read", float64(50000),
				"output", float64(800),
			),
			"slice", nil,
		),
		"compare", pyjson.O(
			"group_by", "account",
			"sessions", int64(2),
			"total", pyjson.O(
				"calls", int64(120),
				"calls_partial", false,
				"input", int64(45000),
				"input_partial", false,
				"cache_write", nil,
				"cache_write_partial", false,
				"cache_read", int64(900000),
				"cache_read_partial", false,
				"output", int64(3200),
				"output_partial", false,
				"total_input", nil,
				"total_input_partial", true,
			),
			"rows", []any{
				pyjson.O(
					"key", "7",
					"label", "Primary Paid",
					"billing_tier", "paid",
					"tool_account_id", int64(7),
					"color", nil,
					"sessions", int64(2),
					"measures", pyjson.O(
						"calls", int64(120),
						"calls_partial", false,
						"input", int64(45000),
						"input_partial", false,
						"cache_write", nil,
						"cache_write_partial", false,
						"cache_read", int64(900000),
						"cache_read_partial", false,
						"output", int64(3200),
						"output_partial", false,
						"total_input", nil,
						"total_input_partial", true,
					),
					"share_pct", float64(100),
				),
			},
		),
		"handoffs", pyjson.O(
			"since", "2026-12-19T12:00:00Z",
			"until", "2026-12-20T12:00:00Z",
			"succeeded", int64(3),
			"failed", int64(1),
			"median_duration_s", int64(18),
			"by_cause", []any{
				pyjson.O("cause", "context", "succeeded", int64(3), "failed", int64(0), "median_duration_s", int64(18)),
				pyjson.O("cause", "quota", "succeeded", int64(0), "failed", int64(1), "median_duration_s", nil),
			},
			"sleep", pyjson.O("hibernated", int64(2), "woken", int64(4), "wake_failed", int64(0), "closed", int64(1)),
		),
		"sessions", []any{
			pyjson.O(
				"id", int64(7159),
				"code", "r46cf",
				"role", "Dev",
				"agent", "odea-gemini",
				"tool", "gemini",
				"machine", "sentinel",
				"repository", "odea",
				"model", "m",
				"reasoning", nil,
				"level", "standard",
				"tool_account_id", int64(7),
				"provider", "google",
				"account_label", "Primary Paid",
				"billing_tier", "paid",
				"launcher", nil,
				"thread_id", int64(5280),
				"thread_subject", "Usage lot 4",
				"context_used", nil,
				"context_max", nil,
				"context_nature", nil,
				"open", true,
				"started_at", "2026-12-20T08:00:00Z",
				"ended_at", nil,
				"measures", pyjson.O(
					"calls", int64(120),
					"calls_partial", false,
					"input", int64(45000),
					"input_partial", false,
					"cache_write", nil,
					"cache_write_partial", false,
					"cache_read", int64(900000),
					"cache_read_partial", false,
					"output", int64(3200),
					"output_partial", false,
					"total_input", nil,
					"total_input_partial", true,
				),
			),
		},
	)
}

func TestUsageCmdFiltersAndParity(t *testing.T) {
	rep := sampleUsagePayload()
	g, seen := fakeDirectOperations(t, rep, nil)

	out, err := g.usageCmd(A{
		"window":       grammar.Str("24h"),
		"slice":        grammar.Str("2026-12-20T07:20:00Z..2026-12-20T09:20:00Z"),
		"billing_tier": grammar.Str("paid"),
		"account":      grammar.Str("7"),
		"project":      grammar.Str("odea"),
		"tool":         grammar.Str("gemini"),
		"level":        grammar.Str("standard"),
		"metric":       grammar.Str("calls"),
		"group_by":     grammar.Str("account"),
		"handoffs":     grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatalf("usageCmd error: %v", err)
	}
	if len(*seen) != 1 || (*seen)[0].method != "GET" {
		t.Fatalf("unexpected calls: %+v", *seen)
	}
	u, err := url.Parse((*seen)[0].path)
	if err != nil {
		t.Fatalf("parse path: %v", err)
	}
	if u.Path != "/api/v3/usage" {
		t.Fatalf("path=%q, want /api/v3/usage", u.Path)
	}
	q := u.Query()
	for k, want := range map[string]string{
		"window":          "24h",
		"slice_from":      "2026-12-20T07:20:00Z",
		"slice_to":        "2026-12-20T09:20:00Z",
		"billing_tier":    "paid",
		"tool_account_id": "7",
		"project":         "odea",
		"tool":            "gemini",
		"level":           "standard",
		"metric":          "calls",
		"group_by":        "account",
	} {
		if got := q.Get(k); got != want {
			t.Errorf("query[%q]=%q, want %q", k, got, want)
		}
	}

	// Text mode: unknown (never 0) and exact median label.
	if !strings.Contains(out.Text, "median of active intervals (calls): 42") {
		t.Errorf("missing median label in text output:\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "Cache write: unknown") {
		t.Errorf("unknown measure must render as unknown:\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "SLEEP/WAKE (separate):") {
		t.Errorf("sleep/wake must be listed separately from handoffs:\n%s", out.Text)
	}

	// --json mode: preserves null for unknown measures.
	jsonOut := out.Output(true)
	if !strings.Contains(jsonOut, `"cache_write": null`) {
		t.Errorf("json output must preserve null for unknown cache_write:\n%s", jsonOut)
	}
}

func TestUsageCmdSessionMinutes(t *testing.T) {
	rep := pyjson.O(
		"session_id", int64(7159),
		"code", "r46cf",
		"role", "Dev",
		"thread_id", int64(5280),
		"thread_subject", "Usage lot 4",
		"tool", "gemini",
		"model", "m",
		"billing_tier", "paid",
		"account_label", "Primary Paid",
		"from", "2026-12-20T08:50:00Z",
		"to", "2026-12-20T09:30:00Z",
		"totals", pyjson.O(
			"calls", int64(12), "calls_partial", false,
			"input", int64(264000), "input_partial", false,
			"cache_write", nil, "cache_write_partial", false,
			"cache_read", int64(1700), "cache_read_partial", false,
			"output", int64(500), "output_partial", false,
			"total_input", nil, "total_input_partial", true,
		),
		"lineage", []any{
			pyjson.O("session_id", int64(7154), "tool", "gemini", "started_at", "2026-12-20T07:00:00Z"),
			pyjson.O("session_id", int64(7159), "tool", "gemini", "started_at", "2026-12-20T08:00:00Z"),
		},
		"minutes", []any{
			pyjson.O(
				"minute", "2026-12-20T08:51:00Z",
				"working_seconds", int64(40),
				"reasoning", nil,
				"measures", pyjson.O(
					"calls", int64(2), "calls_partial", false,
					"input", int64(264000), "input_partial", false,
					"cache_write", nil, "cache_write_partial", false,
					"cache_read", int64(1700), "cache_read_partial", false,
					"output", int64(100), "output_partial", false,
					"total_input", nil, "total_input_partial", true,
				),
				"hit_rate_pct", float64(0.6),
				"pause_seconds", nil,
				"events", []any{},
			),
		},
	)
	g, seen := fakeDirectOperations(t, rep, nil)
	out, err := g.usageCmd(A{
		"usage_session": grammar.Int64(7159),
		"minutes":       grammar.Bool(true),
		"from":          grammar.Str("2026-12-20T08:50:00Z"),
		"to":            grammar.Str("2026-12-20T09:30:00Z")}, nil)
	if err != nil {
		t.Fatalf("usageSessionCmd error: %v", err)
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0].path, "/api/v3/usage/sessions/7159/minutes?") {
		t.Fatalf("unexpected path: %+v", *seen)
	}
	if !strings.Contains(out.Text, "Lineage: #7154 -> #7159") || !strings.Contains(out.Text, "2026-12-20T08:51:00Z") {
		t.Errorf("unexpected session minutes text:\n%s", out.Text)
	}
}

func TestUsageCmdValidation(t *testing.T) {
	g, _ := fakeDirectOperations(t, pyjson.New(), nil)
	for _, tc := range []struct {
		name string
		a    A
	}{
		{"minutes without usage-session", A{"minutes": grammar.Bool(true)}},
		{"from without to", A{"from": grammar.Str("08:00")}},
		{"bad slice", A{"slice": grammar.Str("08:00")}},
		{"inverted slice", A{"slice": grammar.Str("09:00..08:00")}},
		{"bad account", A{"account": grammar.Str("abc")}},
		{"non-positive usage-session", A{"usage_session": grammar.Int64(0)}},
	} {
		if _, err := g.usageCmd(tc.a, nil); err == nil {
			t.Errorf("%s: expected usage error, got nil", tc.name)
		}
	}
}

func TestUsageGrammarRejectsTierAlone(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Parse([]string{"usage", "--tier", "paid"}); err == nil {
		t.Fatal("--tier alone must be rejected in favor of --billing-tier")
	}
	req, err := g.Parse([]string{"usage", "--billing-tier", "paid", "--usage-session", "42", "--minutes"})
	if err != nil {
		t.Fatalf("valid usage flags rejected: %v", err)
	}
	if req.Session != nil {
		t.Fatalf("--usage-session must not overwrite global caller session: %v", *req.Session)
	}
}

func TestUsageAccessControlBoundaries(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("unidentified caller is refused without calling usage API", func(t *testing.T) {
		usageCalled := false
		sv := &Service{
			Machine: fakeMachine{},
			Grammar: g,
			API: rawAPI(func(method, path string, body any, session int64) (any, error) {
				if path != "/api/v3/connector/sessions" {
					usageCalled = true
				}
				return apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{}}, nil
			}),
		}
		rep := callHandle(t, sv, wireRequest{V: int64(g.Protocol), Command: "usage", Args: commandArgs{}}, 4242, true)
		if code, _ := pyjson.IntValue(rep.Get("code")); code != grammar.REFUSAL {
			t.Fatalf("expected REFUSAL, got %+v", rep)
		}
		if usageCalled {
			t.Fatal("usage API must never be called without an identified session")
		}
	})

	t.Run("caller session ID is always forwarded and never overridden by --usage-session", func(t *testing.T) {
		var seenSessions []int64
		var seenPaths []string
		sv := &Service{
			Machine: fakeMachine{},
			Grammar: g,
			API: rawAPI(func(method, path string, body any, session int64) (any, error) {
				if path == "/api/v3/connector/sessions" {
					key := "key-99"
					return apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{{
						ID: 99, SessionID: 99, Code: "r46cf", Handle: "odea-gemini@workstation",
						AgentType: "gemini", SessionKey: &key,
					}}}, nil
				}
				seenSessions = append(seenSessions, session)
				seenPaths = append(seenPaths, path)
				return nil, api.DecodeRefusal(404, []byte(`{"error":"session_not_found","message":"Session not found."}`))
			}),
		}
		rep := callHandle(t, sv, wireRequest{
			V:       int64(g.Protocol),
			Command: "usage",
			Hints:   map[string]string{"ODEA_SESSION_ID": "99"},
			Args:    commandArgs{"usage_session": int64(7159), "minutes": true},
		}, 0, false)
		if code, _ := pyjson.IntValue(rep.Get("code")); code != grammar.REFUSAL {
			t.Fatalf("expected REFUSAL on 404, got %+v", rep)
		}
		if len(seenSessions) != 1 || seenSessions[0] != 99 {
			t.Fatalf("expected caller session 99 forwarded to API, got %v", seenSessions)
		}
		if len(seenPaths) != 1 || seenPaths[0] != "/api/v3/usage/sessions/7159/minutes" {
			t.Fatalf("unexpected path %v", seenPaths)
		}
	})
}

func TestAppendQuotaEstimatesText(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	var b strings.Builder
	appendQuotaEstimatesText(&b, nil)
	if b.Len() != 0 {
		t.Fatalf("no estimates must print nothing: %q", b.String())
	}
	appendQuotaEstimatesText(&b, []apiv3.UsagePaidQuotaEstimate{
		{AccountLabel: "acc-a", Window: "5h", Status: apiv3.QuotaEstimateMeasured, EstimatedSharePct: f(12.5), ErrorMarginPct: f(3), MeasureCount: 4, UnpricedShare: 0.25},
		{AccountLabel: "acc-b", Window: "5h", Status: apiv3.QuotaEstimateInsufficientGauge, EstimatedSharePct: f(8), MeasureCount: 1},
		{AccountLabel: "acc-c", Window: "7d", Status: apiv3.QuotaEstimateNoSessionMeasures},
	})
	got := b.String()
	for _, want := range []string{
		"QUOTA ESTIMATES",
		"share ~12.5 pts +/- 3.0  (measures=4, status=measured)  unpriced=25% unsplit=0%",
		"share ~8.0 pts, margin unknown  (measures=1, status=insufficient_gauge)",
		"share unknown  (measures=0, status=no_session_measures)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "share ~8.0 pts +/-") {
		t.Fatalf("a share without margin must say margin unknown:\n%s", got)
	}
}

func TestUsageSubscriptionsCmd(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	req, err := g.Parse([]string{"usage", "--subscriptions", "--json"})
	if err != nil {
		t.Fatalf("Parse usage --subscriptions --json failed: %v", err)
	}
	if !req.JSON {
		t.Fatal("expected JSON flag to be set")
	}

	var seenPath string
	sv := &Service{
		Machine: fakeMachine{},
		Grammar: g,
		API: rawAPI(func(method, path string, body any, session int64) (any, error) {
			if path == "/api/v3/connector/sessions" {
				key := "key-99"
				return apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{{
					ID: 99, SessionID: 99, Code: "r46cf", Handle: "odea-gemini@workstation",
					AgentType: "gemini", SessionKey: &key,
				}}}, nil
			}
			seenPath = path
			used := 25.0
			left := 75.0
			resets := "2026-12-28T17:00:00Z"
			starts := "2026-12-28T12:00:00Z"
			return apiv3.UsageSubscriptionsResponse{
				Now: "2026-12-28T12:00:00Z",
				Subscriptions: []apiv3.UsageSubscriptionItem{
					{
						ID:          11,
						Name:        "Alice Pro",
						Provider:    "anthropic",
						BillingTier: apiv3.BillingTierPaid,
						Availability: apiv3.UsageSubscriptionAvailability{
							Available: true,
							Reason:    apiv3.AvailabilityReady,
						},
						Windows: []apiv3.UsageSubscriptionWindow{
							{
								Scope:      "all",
								Window:     "5h",
								ShareUsed:  &used,
								ShareLeft:  &left,
								ResetsAt:   &resets,
								StartsAt:   &starts,
								MeasuredAt: "2026-12-28T11:58:00Z",
								Outdated:   false,
							},
						},
						Credits: []apiv3.UsageSubscriptionCredit{},
					},
				},
			}, nil
		}),
	}
	rep := callHandle(t, sv, wireRequest{
		V:       int64(g.Protocol),
		Command: "usage",
		Hints:   map[string]string{"ODEA_SESSION_ID": "99"},
		Args:    commandArgs{"subscriptions": true},
	}, 0, false)
	if seenPath != "/api/v3/usage/subscriptions" {
		t.Fatalf("path = %q, want /api/v3/usage/subscriptions", seenPath)
	}
	if code, _ := pyjson.IntValue(rep.Get("code")); code != grammar.OK {
		t.Fatalf("expected OK, got %+v", rep)
	}
	text := pyjson.Str(rep.Get("output"))
	if !strings.Contains(text, "Alice Pro (anthropic · paid) — ready") || !strings.Contains(text, "left=75.0%") {
		t.Fatalf("unexpected text output:\n%s", text)
	}
}
