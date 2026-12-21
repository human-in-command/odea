package claude

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

// RateLimitFreshness is the maximum age of a status-line `rate_limits`
// snapshot before it is considered stale and omitted from ReadSessionQuotas.
const RateLimitFreshness = 30 * time.Minute

type rateLimitSnapshot struct {
	window      string
	usedPercent float64
	resetsAt    *int64
}

type rateLimitEntry struct {
	UsedPercentage json.RawMessage `json:"used_percentage"`
	ResetsAt       json.RawMessage `json:"resets_at"`
}

type rateLimitsPayload struct {
	RateLimits json.RawMessage `json:"rate_limits"`
	FiveHour   json.RawMessage `json:"five_hour"`
	SevenDay   json.RawMessage `json:"seven_day"`
}

// ParseStatusLineRateLimits (pure) extracts Claude Code's `rate_limits`
// windows (`five_hour` -> `"5h"`, `seven_day` -> `"week"`) from a status-line
// JSON payload.
func ParseStatusLineRateLimits(data any) []rateLimitSnapshot {
	if data == nil {
		return nil
	}
	var raw json.RawMessage
	switch x := data.(type) {
	case json.RawMessage:
		raw = x
	case []byte:
		raw = x
	default:
		b, err := json.Marshal(data)
		if err != nil {
			return nil
		}
		raw = b
	}
	var p rateLimitsPayload
	if !unmarshalObject(raw, &p) {
		return nil
	}
	var nested rateLimitsPayload
	if unmarshalObject(p.RateLimits, &nested) {
		p = nested
	}
	specs := []struct {
		raw    json.RawMessage
		window string
	}{
		{p.FiveHour, "5h"},
		{p.SevenDay, "week"},
	}
	var out []rateLimitSnapshot
	for _, spec := range specs {
		var entry rateLimitEntry
		if !unmarshalObject(spec.raw, &entry) {
			continue
		}
		pct, ok := rawFloat64(entry.UsedPercentage)
		if !ok || math.IsNaN(pct) || math.IsInf(pct, 0) || pct < 0 {
			continue
		}
		if pct > 100 {
			pct = 100
		}
		out = append(out, rateLimitSnapshot{
			window:      spec.window,
			usedPercent: pct,
			resetsAt:    parseResetsAt(entry.ResetsAt),
		})
	}
	return out
}

func parseResetsAt(raw json.RawMessage) *int64 {
	if !rawIsPresent(raw) {
		return nil
	}
	if n, ok := rawStrictInt(raw); ok && n > 0 {
		v64 := int64(n)
		return &v64
	}
	if f, ok := rawStrictFloat64(raw); ok && f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0) {
		n := int64(f)
		return &n
	}
	if s, ok := rawString(raw); ok {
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

func (c *Claude) shimStatusLine(data claudeHookInput, svc contract.ShimService) int {
	if svc != nil && len(ParseStatusLineRateLimits(data.RateLimits)) > 0 {
		var rl map[string]any
		_ = json.Unmarshal(data.RateLimits, &rl)
		svc.Send(contract.SignalRateLimits, contract.Signal{
			Tool:       Tool,
			RateLimits: rl,
		}, statusLineSignalTimeout, false)
	}
	return 0
}

var _ contract.SessionQuotas = (*Claude)(nil)
var _ contract.RateLimitsRecorder = (*Claude)(nil)
