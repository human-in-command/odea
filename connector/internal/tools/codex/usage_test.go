package codex

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func msg(method, params string) Message {
	return Message{Method: method, Params: json.RawMessage(params)}
}

func TestContextFillFromTokenUsage(t *testing.T) {
	c := trialCodex(t, nil)
	s := &contract.LocalSession{Tool: Tool, Key: trialThread}
	if got, _ := c.ReadContext(s); got != nil {
		t.Fatalf("nothing known yet: %+v", got)
	}
	c.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","turnId":"t",
		"tokenUsage":{"last":{"totalTokens":50000},"total":{"totalTokens":120000},"modelContextWindow":200000}}`))
	got, _ := c.ReadContext(s)
	if got == nil || got.Used != 50000 || got.Max != 200000 || got.Nature != contract.NatureFill {
		t.Fatalf("context: %+v", got)
	}
	// A window the daemon does not state is not a measure.
	c.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"other","tokenUsage":{"last":{"totalTokens":9},"modelContextWindow":null}}`))
	if got, _ := c.ReadContext(&contract.LocalSession{Key: "other"}); got != nil {
		t.Fatalf("no window: %+v", got)
	}
}

func TestUsageLimitIsReported(t *testing.T) {
	c := trialCodex(t, nil)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	c.usage.now = func() time.Time { return now }
	var provider, window, detail string
	var resume time.Time
	calls := 0
	c.OnPlanExhausted(func(p, w string, r time.Time, d string) { calls++; provider, window, resume, detail = p, w, r, d })

	reset := now.Add(3 * time.Hour).Unix()
	c.usage.Handle(msg("account/rateLimits/updated", `{"rateLimits":{"primary":{"usedPercent":100,"windowDurationMins":300,"resetsAt":`+
		json.Number(itoa(reset)).String()+`},"secondary":{"usedPercent":40,"windowDurationMins":10080}}}`))

	// A retried error, or one that is not a limit, is not reported.
	c.usage.Handle(msg("error", `{"threadId":"x","turnId":"t","willRetry":true,"error":{"message":"m","codexErrorInfo":"usageLimitExceeded"}}`))
	c.usage.Handle(msg("error", `{"threadId":"x","turnId":"t","willRetry":false,"error":{"message":"m","codexErrorInfo":"badRequest"}}`))
	c.usage.Handle(msg("error", `{"threadId":"x","turnId":"t","willRetry":false,"error":{"message":"m","codexErrorInfo":{"httpConnectionFailed":{}}}}`))
	if calls != 0 {
		t.Fatalf("reported %d times without a limit", calls)
	}

	c.usage.Handle(msg("error", `{"threadId":"x","turnId":"t","willRetry":false,"error":{"message":"You hit your usage limit","codexErrorInfo":"usageLimitExceeded"}}`))
	if calls != 1 || provider != "openai" || window != "5h" || !resume.Equal(time.Unix(reset, 0).UTC()) || detail == "" {
		t.Fatalf("calls=%d %q %q %v %q", calls, provider, window, resume, detail)
	}

	// Without a measured window: transient, retried soon.
	c2 := trialCodex(t, nil)
	c2.usage.now = func() time.Time { return now }
	c2.OnPlanExhausted(func(_, w string, r time.Time, _ string) { window, resume = w, r })
	c2.usage.Handle(msg("error", `{"threadId":"x","turnId":"t","willRetry":false,"error":{"message":"m","codexErrorInfo":"rateLimitExceeded"}}`))
	if window != "5h" || !resume.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("fallback: %q %v", window, resume)
	}

	// A weekly window spent: the week.
	long := int64(10080)
	r2 := now.Add(48 * time.Hour).Unix()
	if w, _ := QuotaWindow("usageLimitExceeded", []rateWindow{{UsedPercent: 100, DurationMin: &long, ResetsAt: &r2}}, now); w != "week" {
		t.Fatalf("weekly: %q", w)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestLaunchStartsMissingDaemon(t *testing.T) {
	c := trialCodex(t, nil)
	c.home = t.TempDir() // no socket there
	asked := 0
	c.startDaemon = func() error { asked++; return errors.New("boom") }
	_, err := c.readyDaemon()
	var r *contract.Refusal
	if !errors.As(err, &r) || asked != 1 {
		t.Fatalf("err=%v asked=%d", err, asked)
	}
}

func TestSessionQuotasFromRateLimits(t *testing.T) {
	c := trialCodex(t, nil)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	c.usage.now = func() time.Time { return now }

	// Without any notification yet: nothing measured.
	if got := c.ReadSessionQuotas(); got != nil {
		t.Fatalf("before notification: want nil, got %+v", got)
	}

	reset5h := now.Add(3 * time.Hour)
	resetWeek := now.Add(5 * 24 * time.Hour)
	c.usage.Handle(msg("account/rateLimits/updated", `{
		"rateLimits": {
			"planType": "plus",
			"primary": {"usedPercent": 25, "windowDurationMins": 300, "resetsAt": `+itoa(reset5h.Unix())+`},
			"secondary": {"usedPercent": 42.5, "windowDurationMins": 10080, "resetsAt": `+itoa(resetWeek.Unix())+`}
		}
	}`))

	got := c.ReadSessionQuotas()
	if got == nil || got.Plan != "plus" || got.Reliability != contract.Observed || len(got.Windows) != 2 {
		t.Fatalf("quotas: %+v", got)
	}
	w0 := got.Windows[0]
	if w0.Window != "5h" || w0.Utilization != 25 || w0.ResetAt != reset5h.Format(time.RFC3339) {
		t.Fatalf("primary window: %+v", w0)
	}
	w1 := got.Windows[1]
	if w1.Window != "week" || w1.Utilization != 42.5 || w1.ResetAt != resetWeek.Format(time.RFC3339) {
		t.Fatalf("secondary window: %+v", w1)
	}

	// Malformed or empty notifications do not overwrite the valid snapshot.
	c.usage.Handle(msg("account/rateLimits/updated", `not json`))
	c.usage.Handle(msg("account/rateLimits/updated", `{"rateLimits":{"primary":null,"secondary":null}}`))
	if again := c.ReadSessionQuotas(); again == nil || len(again.Windows) != 2 {
		t.Fatalf("after ignored notifications: %+v", again)
	}

	// At the exact freshness boundary: still valid.
	c.usage.now = func() time.Time { return now.Add(RateLimitFreshness) }
	if boundary := c.ReadSessionQuotas(); boundary == nil || len(boundary.Windows) != 2 {
		t.Fatalf("at freshness boundary: %+v", boundary)
	}

	// Past the freshness threshold: nothing measured instead of stale figures.
	c.usage.now = func() time.Time { return now.Add(RateLimitFreshness + time.Second) }
	if stale := c.ReadSessionQuotas(); stale != nil {
		t.Fatalf("stale quotas: want nil, got %+v", stale)
	}
}

func TestSessionQuotasFreeTierFromPlanType(t *testing.T) {
	for _, tt := range []struct {
		planType string
		free     bool
	}{
		{"free", true},
		{"plus", false},
	} {
		c := trialCodex(t, nil)
		c.usage.Handle(msg("account/rateLimits/updated", `{"rateLimits":{"planType":"`+tt.planType+
			`","primary":{"usedPercent":25,"windowDurationMins":300}}}`))
		got := c.ReadSessionQuotas()
		if got == nil || got.FreeTier != tt.free {
			t.Errorf("planType %q: quotas %+v", tt.planType, got)
		}
	}
}

func TestSessionQuotasResetAndWindowNames(t *testing.T) {
	c := trialCodex(t, nil)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	c.usage.now = func() time.Time { return now }

	// Primary already resets in 10 min; secondary resets in 2 days (no resetsAt on a second case).
	soonReset := now.Add(10 * time.Minute)
	laterReset := now.Add(48 * time.Hour)
	c.usage.Handle(msg("account/rateLimits/updated", `{
		"rateLimits": {
			"primary": {"usedPercent": 0, "windowDurationMins": 300, "resetsAt": `+itoa(soonReset.Unix())+`},
			"secondary": {"usedPercent": 60, "windowDurationMins": 1440, "resetsAt": `+itoa(laterReset.Unix())+`}
		}
	}`))

	// 0% used is a valid measurement.
	got := c.ReadSessionQuotas()
	if got == nil || len(got.Windows) != 2 || got.Windows[0].Utilization != 0 || got.Windows[1].Window != "day" {
		t.Fatalf("initial: %+v", got)
	}

	// Once primary's resetsAt has passed (still within RateLimitFreshness), only secondary remains.
	c.usage.now = func() time.Time { return soonReset }
	got = c.ReadSessionQuotas()
	if got == nil || len(got.Windows) != 1 || got.Windows[0].Window != "day" || got.Windows[0].Utilization != 60 {
		t.Fatalf("after primary reset: %+v", got)
	}

	// Missing resetsAt keeps empty ResetAt; missing duration uses fallback names.
	c.usage.now = func() time.Time { return now }
	c.usage.Handle(msg("account/rateLimits/updated", `{
		"rateLimits": {
			"primary": {"usedPercent": 15},
			"secondary": {"usedPercent": 50}
		}
	}`))
	got = c.ReadSessionQuotas()
	if got == nil || len(got.Windows) != 2 {
		t.Fatalf("fallback windows: %+v", got)
	}
	if got.Windows[0].Window != "5h" || got.Windows[0].ResetAt != "" || got.Windows[1].Window != "week" || got.Windows[1].ResetAt != "" {
		t.Fatalf("fallback names/reset: %+v", got.Windows)
	}
}

func TestWindowNameFromDuration(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	for _, tc := range []struct {
		dur      *int64
		fallback string
		want     string
	}{
		{p(300), "5h", "5h"},
		{p(180), "5h", "3h"},
		{p(1440), "5h", "day"},
		{p(10080), "5h", "week"},
		{p(43200), "5h", "month"},
		{p(2880), "5h", "2d"},
		{p(45), "5h", "45m"},
		{nil, "week", "week"},
		{p(0), "", "5h"},
	} {
		if got := WindowNameFromDuration(tc.dur, tc.fallback); got != tc.want {
			t.Errorf("WindowNameFromDuration(%v, %q) = %q, want %q", tc.dur, tc.fallback, got, tc.want)
		}
	}
}

func TestTokensFromTokenUsage(t *testing.T) {
	c := trialCodex(t, nil)
	s := &contract.LocalSession{Tool: Tool, Key: trialThread}
	if got, _ := c.ReadTokens(s); got != nil {
		t.Fatalf("nothing counted yet: %+v", got)
	}
	// The cumulated `total`, in contract terms (the recorded daemon shape):
	// input outside cache = 14400 - 1200.
	c.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{
		"total":{"totalTokens":14520,"inputTokens":14400,"cachedInputTokens":1200,"cacheWriteInputTokens":10,"outputTokens":120},
		"last":{"totalTokens":6030,"inputTokens":6000,"cachedInputTokens":500,"cacheWriteInputTokens":0,"outputTokens":30},
		"modelContextWindow":258400}}`))
	got, _ := c.ReadTokens(s)
	want := contract.Tokens{Input: 13200, Output: 120, CacheRead: 1200, CacheWrite: 10, Requests: 1, WithCacheWrite: true, WithRequests: true}
	if got == nil || *got != want {
		t.Fatalf("tokens: got %+v want %+v", got, want)
	}
	if c.ReadTokensCondition(s) != "" {
		t.Fatal("the token read holds")
	}

	// A repeated total is not a new model call.
	c.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{
		"total":{"totalTokens":14520,"inputTokens":14400,"cachedInputTokens":1200,"cacheWriteInputTokens":10,"outputTokens":120},
		"last":{"totalTokens":6030,"inputTokens":6000,"cachedInputTokens":500,"cacheWriteInputTokens":0,"outputTokens":30},
		"modelContextWindow":258400}}`))
	got, _ = c.ReadTokens(s)
	if got == nil || *got != want {
		t.Fatalf("tokens after repeated total: got %+v want %+v", got, want)
	}

	// A following total replaces (it is cumulated by the daemon), counted
	// even without a stated window or totalTokens; a cached part larger than
	// the input clamps the outside part at zero.
	c.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{
		"total":{"inputTokens":100,"cachedInputTokens":130,"cacheWriteInputTokens":0,"outputTokens":5},
		"modelContextWindow":null}}`))
	got, _ = c.ReadTokens(s)
	want = contract.Tokens{Input: 0, Output: 5, CacheRead: 130, Requests: 2, WithCacheWrite: true, WithRequests: true}
	if got == nil || *got != want {
		t.Fatalf("tokens after a total without window: got %+v want %+v", got, want)
	}

	// No cumulated total: the last requests add up.
	c2 := trialCodex(t, nil)
	c2.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{"last":{"totalTokens":100,"inputTokens":90,"cachedInputTokens":10,"outputTokens":10}}}`))
	c2.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{"last":{"totalTokens":50,"inputTokens":40,"cachedInputTokens":5,"cacheWriteInputTokens":2,"outputTokens":3}}}`))
	got, _ = c2.ReadTokens(s)
	want = contract.Tokens{Input: 115, Output: 13, CacheRead: 15, CacheWrite: 2, Requests: 2, WithCacheWrite: true, WithRequests: true}
	if got == nil || *got != want {
		t.Fatalf("tokens added up from last: got %+v want %+v", got, want)
	}
}

func TestTokensRequestsAcrossRestart(t *testing.T) {
	c1 := trialCodex(t, nil)
	s := &contract.LocalSession{Tool: Tool, Key: trialThread}

	// Sanitized daemon notifications (two calls, then a repeated total snapshot).
	call1 := `{"threadId":"` + trialThread + `","turnId":"turn-1","tokenUsage":{"total":{"totalTokens":1230,"inputTokens":1200,"cachedInputTokens":100,"cacheWriteInputTokens":0,"outputTokens":30,"reasoningOutputTokens":10},"last":{"totalTokens":1230,"inputTokens":1200,"cachedInputTokens":100,"cacheWriteInputTokens":0,"outputTokens":30,"reasoningOutputTokens":10},"modelContextWindow":258400}}`
	call2 := `{"threadId":"` + trialThread + `","turnId":"turn-2","tokenUsage":{"total":{"totalTokens":3660,"inputTokens":3600,"cachedInputTokens":300,"cacheWriteInputTokens":0,"outputTokens":60,"reasoningOutputTokens":25},"last":{"totalTokens":2430,"inputTokens":2400,"cachedInputTokens":200,"cacheWriteInputTokens":0,"outputTokens":30,"reasoningOutputTokens":15},"modelContextWindow":258400}}`
	call3 := `{"threadId":"` + trialThread + `","turnId":"turn-3","tokenUsage":{"total":{"totalTokens":8490,"inputTokens":8400,"cachedInputTokens":700,"cacheWriteInputTokens":0,"outputTokens":90,"reasoningOutputTokens":40},"last":{"totalTokens":4830,"inputTokens":4800,"cachedInputTokens":400,"cacheWriteInputTokens":0,"outputTokens":30,"reasoningOutputTokens":15},"modelContextWindow":258400}}`

	c1.usage.Handle(msg("thread/tokenUsage/updated", call1))
	c1.usage.Handle(msg("thread/tokenUsage/updated", call2))
	c1.usage.Handle(msg("thread/tokenUsage/updated", call2)) // repeated total

	got, _ := c1.ReadTokens(s)
	want := contract.Tokens{Input: 3300, Output: 60, CacheRead: 300, Requests: 2, WithCacheWrite: true, WithRequests: true}
	if got == nil || *got != want {
		t.Fatalf("before restart: got %+v want %+v", got, want)
	}

	// Simulate connector restart: fresh Codex sharing the same state directory.
	c2 := trialCodex(t, nil)
	c2.mailboxes = c1.mailboxes
	got, _ = c2.ReadTokens(s)
	if got == nil || *got != want {
		t.Fatalf("after restart before new event: got %+v want %+v", got, want)
	}

	// A replayed notification with the same total does not increment Requests.
	c2.usage.Handle(msg("thread/tokenUsage/updated", call2))
	got, _ = c2.ReadTokens(s)
	if got == nil || *got != want {
		t.Fatalf("after restart with repeated total: got %+v want %+v", got, want)
	}

	// A new notification whose total moved increments Requests from the persisted count.
	c2.usage.Handle(msg("thread/tokenUsage/updated", call3))
	want = contract.Tokens{Input: 7700, Output: 90, CacheRead: 700, Requests: 3, WithCacheWrite: true, WithRequests: true}
	got, _ = c2.ReadTokens(s)
	if got == nil || *got != want {
		t.Fatalf("after restart with moved total: got %+v want %+v", got, want)
	}
}

func TestReadTokensWithCacheWrite(t *testing.T) {
	s := &contract.LocalSession{Tool: Tool, Key: trialThread}

	// Explicit cacheWriteInputTokens=0 -> WithCacheWrite: true.
	cMeasured := trialCodex(t, nil)
	cMeasured.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{
		"total":{"inputTokens":100,"cachedInputTokens":20,"cacheWriteInputTokens":0,"outputTokens":5}}}`))
	got, _ := cMeasured.ReadTokens(s)
	if got == nil || !got.WithCacheWrite || got.CacheWrite != 0 {
		t.Fatalf("expected WithCacheWrite=true with CacheWrite=0, got %+v", got)
	}

	// Omitted cacheWriteInputTokens -> WithCacheWrite: false.
	cUnreported := trialCodex(t, nil)
	cUnreported.usage.Handle(msg("thread/tokenUsage/updated", `{"threadId":"`+trialThread+`","tokenUsage":{
		"total":{"inputTokens":100,"cachedInputTokens":20,"outputTokens":5}}}`))
	got, _ = cUnreported.ReadTokens(s)
	if got == nil || got.WithCacheWrite || got.CacheWrite != 0 {
		t.Fatalf("expected WithCacheWrite=false when omitted, got %+v", got)
	}
}

// joinedTo: `c` holds a client joined to a fake daemon that gives `a`.
func joinedTo(t *testing.T, c *Codex, a answer) {
	t.Helper()
	sock := filepath.Join(shortFolder(t), "control.sock")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	probe := realProbe(t)
	d := NewDaemon(sock, nil)
	d.compose = func() (net.Conn, error) {
		client, server := net.Pipe()
		go serveDaemon(server, probe, a)
		return client, nil
	}
	joined := onJoined(d)
	c.dmu.Lock()
	c.daemon = d
	c.dmu.Unlock()
	d.Start()
	await(t, joined)
}

func rateLimitsAnswer(result string) answer {
	return answer{method: rateLimitsReadMethod, result: json.RawMessage(result), asked: &atomic.Int32{}}
}

func TestRateLimitsAreReadWithoutSession(t *testing.T) {
	c := trialCodex(t, nil)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	c.usage.now = func() time.Time { return now }
	reset := now.Add(3 * time.Hour)
	a := rateLimitsAnswer(`{"rateLimits":{"planType":"plus","primary":{"usedPercent":25,` +
		`"windowDurationMins":300,"resetsAt":` + itoa(reset.Unix()) + `},"secondary":null}}`)
	joinedTo(t, c, a)

	got := c.ReadSessionQuotas()
	if got == nil || got.Plan != "plus" || len(got.Windows) != 1 {
		t.Fatalf("quotas: %+v", got)
	}
	if w := got.Windows[0]; w.Window != "5h" || w.Utilization != 25 || w.ResetAt != reset.Format(time.RFC3339) {
		t.Fatalf("window: %+v", w)
	}

	// The reading is recent: no other request until it is too old.
	now = now.Add(RateLimitFreshness)
	c.ReadSessionQuotas()
	if n := a.asked.Load(); n != 1 {
		t.Fatalf("requests while recent: %d", n)
	}
	now = now.Add(time.Second)
	c.ReadSessionQuotas()
	if n := a.asked.Load(); n != 2 {
		t.Fatalf("requests once too old: %d", n)
	}
}

func TestRecentNotificationAvoidsTheRead(t *testing.T) {
	c := trialCodex(t, nil)
	a := rateLimitsAnswer(`{}`)
	joinedTo(t, c, a)
	c.usage.Handle(msg("account/rateLimits/updated", `{"rateLimits":{"primary":{"usedPercent":7}}}`))
	if got := c.ReadSessionQuotas(); got == nil || len(got.Windows) != 1 || a.asked.Load() != 0 {
		t.Fatalf("quotas: %+v, requests: %d", got, a.asked.Load())
	}
}

func TestFailedRateLimitsReadLeavesThePlanUnmeasured(t *testing.T) {
	unknown := realProbe(t)
	for name, tc := range map[string]struct {
		given answer
		why   string
	}{
		"no window":      {answer{result: json.RawMessage(`{"rateLimits":{}}`)}, readEmpty},
		"refusal":        {answer{err: &RPCError{Code: -32000, Message: "not logged in"}}, readRefused},
		"timeout":        {answer{}, readUnanswered},
		"unknown method": {answer{err: unknownMethod(unknown, rateLimitsReadMethod)}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := trialCodex(t, nil)
			if tc.why == readUnanswered {
				c.rateLimitsTimeout = 50 * time.Millisecond
			}
			now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
			c.usage.now = func() time.Time { return now }
			a := tc.given
			a.method, a.asked = rateLimitsReadMethod, &atomic.Int32{}
			joinedTo(t, c, a)

			// One request per interval, however often the plan is looked at.
			for range 3 {
				got := c.ReadSessionQuotas()
				if tc.why == "" && got != nil {
					t.Fatalf("want nil, got %+v", got)
				}
				if tc.why != "" && (got == nil || len(got.Windows) != 0 || got.Unmeasured != tc.why) {
					t.Fatalf("want %q, got %+v", tc.why, got)
				}
			}
			if n := a.asked.Load(); n != 1 {
				t.Fatalf("requests in the interval: %d", n)
			}
			now = now.Add(rateLimitsReadEvery)
			c.ReadSessionQuotas()
			if n := a.asked.Load(); n != 2 {
				t.Fatalf("requests after the interval: %d", n)
			}
		})
	}
}

// unknownMethod: the real refusal of an unknown method, from a daemon whose
// list no longer holds `method`.
func unknownMethod(probe *RPCError, method string) *RPCError {
	return &RPCError{Code: probe.Code, Message: strings.ReplaceAll(probe.Message, "`"+method+"`, ", "")}
}

func TestRateLimitsReadStartsNothing(t *testing.T) {
	c := trialCodex(t, nil)
	c.startDaemon = func() error { t.Fatal("daemon started"); return nil }
	if got := c.ReadSessionQuotas(); got != nil || c.daemonIfStarted() != nil {
		t.Fatalf("quotas: %+v, client created: %v", got, c.daemonIfStarted() != nil)
	}
}
