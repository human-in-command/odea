package codex

// Read from the daemon's notifications, which arrive for every thread, with no request. account/rateLimits/read is sent only when no recent
// notification exists, and only to a daemon already joined.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

const Provider = "openai"

// Exceeds the 15 min server cadence plus the 5 min connector loop, so every measurement reaches Odea. An idle Codex stops re-reporting,
// so the server keeps the real measurement time.
const RateLimitFreshness = 30 * time.Minute

const (
	rateLimitsReadMethod = "account/rateLimits/read"
	rateLimitsReadEvery  = 5 * time.Minute
)

// Why a request for the plan's windows gave none. Fixed texts: the daemon's own errors can hold local paths.
const (
	readUnanswered = "the Codex daemon did not answer the rate limits read"
	readRefused    = "the Codex daemon refused the rate limits read"
	readEmpty      = "the Codex daemon reported no rate limit window"
)

type contextFill struct {
	used, max int64
	at        string
}

type rateWindow struct {
	UsedPercent float64 `json:"usedPercent"`
	DurationMin *int64  `json:"windowDurationMins"`
	ResetsAt    *int64  `json:"resetsAt"`
	fallback    string
}

type usageTracker struct {
	mu        sync.Mutex
	fills     map[string]contextFill
	tokens    map[string]contract.Tokens
	dir       func() string
	windows   []rateWindow
	windowsAt time.Time
	plan      string
	onPlan    func(provider, window string, resume time.Time, detail string)
	now       func() time.Time
	askedAt   time.Time
	unread    string
}

type persistedTokens struct {
	Input          int64 `json:"input"`
	Output         int64 `json:"output"`
	CacheRead      int64 `json:"cache_read"`
	CacheWrite     int64 `json:"cache_write"`
	Requests       int64 `json:"requests"`
	WithCacheWrite bool  `json:"with_cache_write,omitempty"`
	WithRequests   bool  `json:"with_requests"`
}

func tokensFile(dir, threadID string) string {
	return filepath.Join(mailboxOf(dir, threadID), "tokens.json")
}

func (u *usageTracker) loadTokens(threadID string) (contract.Tokens, bool) {
	if u.dir == nil {
		return contract.Tokens{}, false
	}
	dir := u.dir()
	if dir == "" {
		return contract.Tokens{}, false
	}
	body, err := os.ReadFile(tokensFile(dir, threadID))
	if err != nil {
		return contract.Tokens{}, false
	}
	var p persistedTokens
	if json.Unmarshal(body, &p) != nil {
		return contract.Tokens{}, false
	}
	return contract.Tokens{
		Input:          p.Input,
		Output:         p.Output,
		CacheRead:      p.CacheRead,
		CacheWrite:     p.CacheWrite,
		Requests:       p.Requests,
		WithCacheWrite: p.WithCacheWrite,
		WithRequests:   p.WithRequests,
	}, true
}

func (u *usageTracker) saveTokens(threadID string, t contract.Tokens) {
	if u.dir == nil {
		return
	}
	dir := u.dir()
	if dir == "" {
		return
	}
	b := mailboxOf(dir, threadID)
	if os.MkdirAll(b, 0o700) != nil {
		return
	}
	body, err := json.Marshal(persistedTokens{
		Input:          t.Input,
		Output:         t.Output,
		CacheRead:      t.CacheRead,
		CacheWrite:     t.CacheWrite,
		Requests:       t.Requests,
		WithCacheWrite: t.WithCacheWrite,
		WithRequests:   t.WithRequests,
	})
	if err != nil {
		return
	}
	f := tokensFile(dir, threadID)
	tmp := f + ".tmp"
	if os.WriteFile(tmp, body, 0o600) != nil {
		return
	}
	_ = os.Rename(tmp, f)
}

func newUsageTracker() *usageTracker {
	return &usageTracker{fills: map[string]contextFill{}, tokens: map[string]contract.Tokens{}, now: time.Now}
}

type usageCounts struct {
	TotalTokens           int64  `json:"totalTokens"`
	InputTokens           int64  `json:"inputTokens"`
	CachedInputTokens     int64  `json:"cachedInputTokens"`
	CacheWriteInputTokens *int64 `json:"cacheWriteInputTokens"`
	OutputTokens          int64  `json:"outputTokens"`
}

// inputTokens counts cached tokens too: the input outside the cache is what remains, clamped at zero.
func tokensOf(u usageCounts) contract.Tokens {
	out := u.InputTokens - u.CachedInputTokens
	if out < 0 {
		out = 0
	}
	var cw int64
	var withCW bool
	if u.CacheWriteInputTokens != nil {
		cw = *u.CacheWriteInputTokens
		withCW = true
	}
	return contract.Tokens{Input: out, Output: u.OutputTokens, CacheRead: u.CachedInputTokens, CacheWrite: cw, WithCacheWrite: withCW}
}

func (c *Codex) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	c.usage.mu.Lock()
	c.usage.onPlan = fn
	c.usage.mu.Unlock()
}

// Brief: it never blocks on the network.
func (u *usageTracker) Handle(m Message) {
	switch m.Method {
	case "thread/tokenUsage/updated":
		var p struct {
			ThreadID   string `json:"threadId"`
			TokenUsage struct {
				Total  usageCounts `json:"total"`
				Last   usageCounts `json:"last"`
				Window *int64      `json:"modelContextWindow"`
			} `json:"tokenUsage"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.ThreadID == "" {
			return
		}
		u.mu.Lock()
		prev, had := u.tokens[p.ThreadID]
		if !had {
			if loaded, ok := u.loadTokens(p.ThreadID); ok {
				prev, had = loaded, true
				u.tokens[p.ThreadID] = prev
			}
		}
		// The counters count even when the daemon states no window. A notification whose total moved counts as one model request; a repeated total does not.
		if t := tokensOf(p.TokenUsage.Total); t.Input+t.Output+t.CacheRead+t.CacheWrite > 0 {
			if prev.WithCacheWrite {
				t.WithCacheWrite = true
			}
			if !had || t.Input != prev.Input || t.Output != prev.Output ||
				t.CacheRead != prev.CacheRead || t.CacheWrite != prev.CacheWrite ||
				t.WithCacheWrite != prev.WithCacheWrite {
				t.Requests = prev.Requests + 1
				t.WithRequests = true
				u.tokens[p.ThreadID] = t
				u.saveTokens(p.ThreadID, t)
			}
		} else if t := tokensOf(p.TokenUsage.Last); t.Input+t.Output+t.CacheRead+t.CacheWrite > 0 {
			cur := prev
			cur.Input += t.Input
			cur.Output += t.Output
			cur.CacheRead += t.CacheRead
			cur.CacheWrite += t.CacheWrite
			if t.WithCacheWrite {
				cur.WithCacheWrite = true
			}
			cur.Requests++
			cur.WithRequests = true
			u.tokens[p.ThreadID] = cur
			u.saveTokens(p.ThreadID, cur)
		}
		if p.TokenUsage.Window != nil && *p.TokenUsage.Window > 0 {
			u.fills[p.ThreadID] = contextFill{used: p.TokenUsage.Last.TotalTokens, max: *p.TokenUsage.Window,
				at: u.now().UTC().Format(time.RFC3339)}
		}
		u.mu.Unlock()
	case "account/rateLimits/updated":
		u.keepRateLimits(m.Params)
	case "error":
		var p struct {
			WillRetry bool `json:"willRetry"`
			Error     struct {
				Message string          `json:"message"`
				Info    json.RawMessage `json:"codexErrorInfo"`
			} `json:"error"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.WillRetry {
			return
		}
		var kind string
		_ = json.Unmarshal(p.Error.Info, &kind) // the object variants are not limits
		if !limitKind(kind) {
			return
		}
		u.mu.Lock()
		cb, w := u.onPlan, append([]rateWindow(nil), u.windows...)
		now := u.now()
		u.mu.Unlock()
		if cb == nil {
			return
		}
		window, resume := QuotaWindow(kind, w, now)
		cb(Provider, window, resume, contract.Truncate("Codex : "+kind+" — "+strings.TrimSpace(p.Error.Message), 300))
	}
}

// False when it states no window: then nothing held is changed.
func (u *usageTracker) keepRateLimits(body json.RawMessage) bool {
	var p struct {
		RateLimits struct {
			Primary   *rateWindow `json:"primary"`
			Secondary *rateWindow `json:"secondary"`
			PlanType  string      `json:"planType"`
		} `json:"rateLimits"`
	}
	if json.Unmarshal(body, &p) != nil {
		return false
	}
	var w []rateWindow
	if p.RateLimits.Primary != nil {
		x := *p.RateLimits.Primary
		x.fallback = "5h"
		w = append(w, x)
	}
	if p.RateLimits.Secondary != nil {
		x := *p.RateLimits.Secondary
		x.fallback = "week"
		w = append(w, x)
	}
	if len(w) == 0 {
		return false
	}
	plan := strings.TrimSpace(p.RateLimits.PlanType)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.windows, u.windowsAt, u.unread = w, u.now(), ""
	if plan != "" {
		u.plan = plan
	}
	return true
}

// Takes the request slot when it returns true.
func (u *usageTracker) readDue() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	if !u.windowsAt.IsZero() && now.Sub(u.windowsAt) <= RateLimitFreshness {
		return false
	}
	if !u.askedAt.IsZero() && now.Sub(u.askedAt) < rateLimitsReadEvery {
		return false
	}
	u.askedAt = now
	return true
}

func (u *usageTracker) noteUnread(why string) {
	u.mu.Lock()
	u.unread = why
	u.mu.Unlock()
}

// Never starts the client or the daemon.
func (c *Codex) readRateLimits() {
	d := c.daemonIfStarted()
	if d == nil {
		return
	}
	if ready, _, _ := d.State(); !ready || !c.usage.readDue() {
		return
	}
	r, err := d.Do(rateLimitsReadMethod, nil, c.rateLimitsTimeout)
	var refused *RPCError
	switch {
	case errors.As(err, &refused):
		if known := ProbeMethods(refused); known != nil && !known[rateLimitsReadMethod] {
			c.usage.noteUnread("")
			return
		}
		c.usage.noteUnread(readRefused)
	case err != nil:
		c.usage.noteUnread(readUnanswered)
	case !c.usage.keepRateLimits(r):
		c.usage.noteUnread(readEmpty)
	}
}

func limitKind(k string) bool {
	switch k {
	case "usageLimitExceeded", "rateLimitExceeded", "sessionBudgetExceeded",
		"apiKeySpendLimitExceeded", "projectSpendLimitExceeded", "organizationSpendLimitExceeded":
		return true
	}
	return false
}

// A spent window (>= 100 %) wins; a short one is `5h`, a longer one `week`. Without a measure: `5h`, retried in 5 min.
func QuotaWindow(kind string, windows []rateWindow, now time.Time) (string, time.Time) {
	for _, w := range windows {
		if w.UsedPercent < 100 || w.ResetsAt == nil {
			continue
		}
		name := "5h"
		if w.DurationMin != nil && *w.DurationMin > 24*60 {
			name = "week"
		}
		return name, time.Unix(*w.ResetsAt, 0).UTC()
	}
	return "5h", now.Add(5 * time.Minute)
}

func WindowNameFromDuration(durationMin *int64, fallback string) string {
	if durationMin == nil || *durationMin <= 0 {
		if fallback != "" {
			return fallback
		}
		return "5h"
	}
	d := *durationMin
	switch {
	case d == 7*24*60:
		return "week"
	case d == 24*60:
		return "day"
	case d >= 28*24*60 && d <= 31*24*60:
		return "month"
	case d%(24*60) == 0:
		return fmt.Sprintf("%dd", d/(24*60))
	case d%60 == 0:
		return fmt.Sprintf("%dh", d/60)
	default:
		return fmt.Sprintf("%dm", d)
	}
}

func RateLimitWindows(windows []rateWindow, measuredAt, now time.Time) []contract.Window {
	if len(windows) == 0 || measuredAt.IsZero() || now.Sub(measuredAt) > RateLimitFreshness {
		return nil
	}
	var out []contract.Window
	seen := make(map[string]bool, len(windows))
	for _, w := range windows {
		if w.UsedPercent < 0 {
			continue
		}
		util := w.UsedPercent
		if util > 100 {
			util = 100
		}
		resetAt := ""
		if w.ResetsAt != nil && *w.ResetsAt > 0 {
			rt := time.Unix(*w.ResetsAt, 0).UTC()
			if !now.Before(rt) {
				continue
			}
			resetAt = rt.Format(time.RFC3339)
		}
		name := WindowNameFromDuration(w.DurationMin, w.fallback)
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, contract.Window{
			Window:      name,
			Utilization: util,
			ResetAt:     resetAt,
		})
	}
	return out
}

const planTypeFree = "free"

func (c *Codex) ReadSessionQuotas() *contract.Quotas {
	c.readRateLimits()
	c.usage.mu.Lock()
	w := append([]rateWindow(nil), c.usage.windows...)
	at := c.usage.windowsAt
	plan := c.usage.plan
	now := c.usage.now()
	unread := c.usage.unread
	c.usage.mu.Unlock()
	windows := RateLimitWindows(w, at, now)
	if len(windows) == 0 {
		if unread != "" {
			return &contract.Quotas{Unmeasured: unread}
		}
		return nil
	}
	return &contract.Quotas{
		Windows:     windows,
		Plan:        plan,
		FreeTier:    plan == planTypeFree,
		Reliability: contract.Observed,
	}
}

func (c *Codex) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	c.usage.mu.Lock()
	f, ok := c.usage.fills[s.Key]
	c.usage.mu.Unlock()
	if !ok {
		return nil, nil
	}
	return &contract.Context{Used: f.used, Max: f.max, At: f.at, Nature: contract.NatureFill}, nil
}

func (c *Codex) ReadContextCondition(*contract.LocalSession) string { return "" }

func (c *Codex) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	if s == nil || s.Key == "" {
		return nil, nil
	}
	c.usage.mu.Lock()
	defer c.usage.mu.Unlock()
	t, ok := c.usage.tokens[s.Key]
	if !ok {
		t, ok = c.usage.loadTokens(s.Key)
		if !ok {
			return nil, nil
		}
		c.usage.tokens[s.Key] = t
	}
	return &t, nil
}

func (c *Codex) ReadTokensCondition(*contract.LocalSession) string { return "" }

var _ contract.ReadsContext = (*Codex)(nil)
var _ contract.ReadsTokens = (*Codex)(nil)
var _ contract.ReportsExhaustedPlan = (*Codex)(nil)
var _ contract.SessionQuotas = (*Codex)(nil)
