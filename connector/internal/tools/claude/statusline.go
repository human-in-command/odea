package claude

import (
	"math"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

// RateLimitFreshness is the maximum age of a status-line `rate_limits`
// snapshot before it is considered stale and omitted from ReadSessionQuotas.
const RateLimitFreshness = 30 * time.Minute

type rateLimitSnapshot struct {
	window      string
	usedPercent float64
	resetsAt    *int64
}

func objField(v any, key string) (any, bool) {
	switch o := v.(type) {
	case *pyjson.Object:
		if o == nil || !o.Has(key) {
			return nil, false
		}
		return o.Get(key), true
	case map[string]any:
		if o == nil {
			return nil, false
		}
		val, ok := o[key]
		return val, ok
	}
	return nil, false
}

func isObj(v any) bool {
	switch o := v.(type) {
	case *pyjson.Object:
		return o != nil
	case map[string]any:
		return o != nil
	}
	return false
}

// ParseStatusLineRateLimits (pure) extracts Claude Code's `rate_limits`
// windows (`five_hour` -> `"5h"`, `seven_day` -> `"week"`) from a status-line
// JSON payload.
func ParseStatusLineRateLimits(data any) []rateLimitSnapshot {
	if !isObj(data) {
		return nil
	}
	rl := data
	if nested, ok := objField(data, "rate_limits"); ok && isObj(nested) {
		rl = nested
	}
	specs := [][2]string{
		{"five_hour", "5h"},
		{"seven_day", "week"},
	}
	var out []rateLimitSnapshot
	for _, spec := range specs {
		entry, ok := objField(rl, spec[0])
		if !ok || !isObj(entry) {
			continue
		}
		rawPct, _ := objField(entry, "used_percentage")
		pct, ok := pyjson.Number(rawPct)
		if !ok || math.IsNaN(pct) || math.IsInf(pct, 0) || pct < 0 {
			continue
		}
		if pct > 100 {
			pct = 100
		}
		rawReset, _ := objField(entry, "resets_at")
		snap := rateLimitSnapshot{
			window:      spec[1],
			usedPercent: pct,
			resetsAt:    parseResetsAt(rawReset),
		}
		out = append(out, snap)
	}
	return out
}

func parseResetsAt(v any) *int64 {
	if v == nil {
		return nil
	}
	if n, ok := pyjson.IntValue(v); ok && n > 0 {
		v64 := int64(n)
		return &v64
	}
	if f, ok := pyjson.Number(v); ok && f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0) {
		n := int64(f)
		return &n
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			n := t.UTC().Unix()
			if n > 0 {
				return &n
			}
		}
	}
	return nil
}

// RateLimitWindows (pure) converts status-line `rate_limits` snapshots into
// Odea quota windows. Returns nil when no measurement was recorded, when it is
// older than RateLimitFreshness, or when every window has already reset.
func RateLimitWindows(snapshots []rateLimitSnapshot, measuredAt, now time.Time) []contract.Window {
	if len(snapshots) == 0 || measuredAt.IsZero() || now.Sub(measuredAt) > RateLimitFreshness {
		return nil
	}
	var out []contract.Window
	seen := make(map[string]bool, len(snapshots))
	for _, s := range snapshots {
		if s.usedPercent < 0 || seen[s.window] {
			continue
		}
		util := s.usedPercent
		if util > 100 {
			util = 100
		}
		resetAt := ""
		if s.resetsAt != nil && *s.resetsAt > 0 {
			rt := time.Unix(*s.resetsAt, 0).UTC()
			if !now.Before(rt) {
				continue
			}
			resetAt = rt.Format(time.RFC3339)
		}
		seen[s.window] = true
		out = append(out, contract.Window{
			Window:      s.window,
			Utilization: util,
			ResetAt:     resetAt,
		})
	}
	return out
}

// RecordRateLimits: contract.RateLimitsRecorder — stores the latest
// `rate_limits` snapshot reported by Claude Code's status line.
func (c *Claude) RecordRateLimits(data any, at time.Time) {
	snaps := ParseStatusLineRateLimits(data)
	if len(snaps) == 0 {
		return
	}
	c.rlmu.Lock()
	c.rateLimits = snaps
	c.rateLimitsAt = at
	c.rlmu.Unlock()
}

func (c *Claude) rateLimitNow() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// ReadSessionQuotas: contract.SessionQuotas — rolling windows from the latest
// recent Claude Code status-line `rate_limits` report, or nil when none is
// held or recent.
func (c *Claude) ReadSessionQuotas() *contract.Quotas {
	c.rlmu.Lock()
	snaps := append([]rateLimitSnapshot(nil), c.rateLimits...)
	at := c.rateLimitsAt
	c.rlmu.Unlock()
	windows := RateLimitWindows(snaps, at, c.rateLimitNow())
	if len(windows) == 0 {
		return nil
	}
	return &contract.Quotas{
		Windows:     windows,
		Reliability: contract.Observed,
	}
}

const statusLineSignalTimeout = 200 * time.Millisecond

func (c *Claude) shimStatusLine(data map[string]any, svc contract.ShimService) int {
	if svc != nil && len(ParseStatusLineRateLimits(data)) > 0 {
		rl, _ := data["rate_limits"].(map[string]any)
		svc.Send(contract.SignalRateLimits, contract.Signal{
			Tool:       Tool,
			RateLimits: rl,
		}, statusLineSignalTimeout, false)
	}
	return 0
}

var _ contract.SessionQuotas = (*Claude)(nil)
var _ contract.RateLimitsRecorder = (*Claude)(nil)
