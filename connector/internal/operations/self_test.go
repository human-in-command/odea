package operations

import (
	"odea/connector/internal/v3fake"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func object(t *testing.T, j string) *pyjson.Object {
	t.Helper()
	v, err := pyjson.Load([]byte(j))
	if err != nil {
		t.Fatal(err)
	}
	return pyjson.Obj(v)
}

const sheet = "GET /api/v3/sessions/61/capabilities"

func TestEffortMetricLine(t *testing.T) {
	m := object(t, `{"model": "claude-opus-5-5", "in_turn": true}`)
	cases := []struct {
		effort string
		said   bool
		want   string
	}{
		{`{"level": "medium", "source": "launch"}`, true,
			"claude-opus-5-5 · effort medium (asked at spawn) · in a turn"},
		{`{"level": "max", "source": "metric"}`, true, "claude-opus-5-5 · effort max · in a turn"},
		{`null`, true, "claude-opus-5-5 · effort: the tool's default · in a turn"},
		{`null`, false, "claude-opus-5-5 · in a turn"},
	}
	for _, c := range cases {
		e := pyjson.Obj(object(t, `{"e": `+c.effort+`}`).Get("e"))
		v := pyjson.Obj(v3fake.Reply(t, sheet, pyjson.O("metrics", m, "effort", e)))
		var resp apiv3.SessionCapabilitiesResponse
		_ = decodeRuntimeJSON(rawBytesOf(v), &resp)
		if got := metricLine(resp.Metrics, resp.Effort, c.said); got != c.want {
			t.Errorf("%s : %q, veut %q", c.effort, got, c.want)
		}
	}
}

func TestMetricLinePercent(t *testing.T) {
	model := "claude-opus-5-5"
	used := 1234567
	maxWin := 2000000
	inTurn := true
	m := apiv3.SessionMetricsMeasured{
		Model:       &model,
		ContextUsed: &used,
		ContextMax:  &maxWin,
		InTurn:      &inTurn,
	}
	e := &apiv3.SessionEffortSummary{Source: "launch", Level: "medium"}
	intPct := 62
	cases := []struct {
		pct       *int
		rawPct    float64
		hasRawPct bool
		want      string
	}{
		{&intPct, 0, false, "claude-opus-5-5 · effort medium (asked at spawn) · context 1,234,567 / 2,000,000 (62%) · in a turn"},
		{nil, 61.7, true, "claude-opus-5-5 · effort medium (asked at spawn) · context 1,234,567 / 2,000,000 (61.7%) · in a turn"},
		{nil, 0, false, "claude-opus-5-5 · effort medium (asked at spawn) · context 1,234,567 / 2,000,000 · in a turn"},
	}
	for _, c := range cases {
		m.Percent = c.pct
		if got := metricLineWithPercent(m, e, true, c.rawPct, c.hasRawPct); got != c.want {
			t.Errorf("percent=(%v,%v,%v) : %q, veut %q", c.pct, c.rawPct, c.hasRawPct, got, c.want)
		}
	}
}

func TestTokensLine(t *testing.T) {
	if tokensLine(nil, Paris) != "" {
		t.Fatal("sans consommation : rien")
	}
	var usage apiv3.SessionUsageSummary
	_ = decodeRuntimeJSON(rawBytesOf(served(t, "usage", `{"input": 264, "output": 48915, "cache_read": 18988304,
		"cache_write": 278025, "requests": 123, "at": "2026-10-01T09:30:00Z"}`)), &usage)
	l := tokensLine(&usage, Paris)
	for _, chunk := range []string{"264 input", "48,915 output", "18,988,304 cache read",
		"278,025 cache write", "123 requests"} {
		if !strings.Contains(l, chunk) {
			t.Errorf("%q n'a pas %q", l, chunk)
		}
	}
}

func TestQuotaLine(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()
	if quotaLine(nil, Paris) != "" {
		t.Fatal("sans compte : rien")
	}
	var q1 apiv3.SessionQuotaSummary
	_ = decodeRuntimeJSON(rawBytesOf(served(t, "quota", `{"tool_account": "Claude", "windows": [
		{"window": "5h", "utilization": 7.0, "unit": "percent", "resets_at": "2026-10-01T12:50:00Z"},
		{"window": "week", "utilization": 43.4, "unit": "percent", "resets_at": null},
		{"window": "solde EUR", "utilization": 12.5, "unit": "amount"}]}`)), &q1)
	l := quotaLine(&q1, Paris)
	want := "quota Claude: 5h 7% (reset 14:50) · week 43% · solde EUR 12.5"
	if l != want {
		t.Errorf("%q, veut %q", l, want)
	}
	var q2 apiv3.SessionQuotaSummary
	_ = decodeRuntimeJSON(rawBytesOf(served(t, "quota", `{"tool_account": "GLM", "windows": []}`)), &q2)
	if l := quotaLine(&q2, Paris); l != "quota GLM: no measurement" {
		t.Errorf("sans fenêtre : %q", l)
	}
}

func served(t *testing.T, key, j string) *pyjson.Object {
	t.Helper()
	v := pyjson.Obj(v3fake.Reply(t, sheet, pyjson.O(key, object(t, j))))
	return pyjson.Obj(v.Get(v.Keys()[0]))
}

func TestWhoamiSeatOutput(t *testing.T) {
	ops := testOps(t, func(method, path string, _ any) (any, error) {
		if method == "GET" && path == "/api/v3/sessions/61/capabilities" {
			return v3fake.Reply(t, sheet, pyjson.O("seat", object(t, `{
				"crew_id": 8,
				"crew_name": "Support",
				"structure_id": 3,
				"structure_name": "Desk",
				"key": "dev",
				"name": "Developer"
			}`))), nil
		}
		return nil, nil
	})
	ops.sid = 61
	ops.ident.SessionID = 61
	ops.ident.Code = "abcde"
	ops.ident.Handle = "dev@nomade"
	ops.ident.AgentType = "gemini"
	ops.ident.Source = "env"
	ops.ident.Detail = "ODEA_SESSION_ID"

	out, err := ops.self(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLine := `seat: Developer (dev) · crew #8 "Support" · structure #3 "Desk"`
	if !strings.Contains(out.Text, wantLine) {
		t.Errorf("whoami text missing seat line:\n got: %s\nwant substring: %s", out.Text, wantLine)
	}
	raw, ok := out.Raw.(selfRawOutput)
	if !ok || raw.Seat == nil || raw.Seat.CrewID != 8 || raw.Seat.Key != "dev" {
		t.Errorf("whoami raw seat mismatch: %+v", out.Raw)
	}
}
