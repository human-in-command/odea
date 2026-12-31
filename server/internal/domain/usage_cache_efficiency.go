package domain

import (
	"math"
	"sort"
	"time"

	"odea/shared/apiv3"
)

const (
	CacheActiveGapMax         = 5 * time.Minute
	CacheGapShortMax          = 30 * time.Minute
	CacheGapMediumMax         = 60 * time.Minute
	CacheColdReloadMinExcess  = int64(20_000)
	CacheColdReloadLookback   = 2 * time.Hour
	coldHitThresholdFallback  = 0.80
	coldHitThresholdActivePad = 0.08
	coldHitThresholdMin       = 0.50
	coldHitThresholdMax       = 0.90
)

type UsageCacheMinute struct {
	Minute     time.Time `json:"minute"`
	Input      int64     `json:"input"`
	CacheRead  int64     `json:"cache_read"`
	CacheWrite int64     `json:"cache_write"`
}

type CacheGapBucket struct {
	Events          int      `json:"events"`
	UncachedTokens  int64    `json:"uncached_tokens"`
	CacheReadTokens int64    `json:"cache_read_tokens"`
	HitRatePct      *float64 `json:"hit_rate_pct"`
}

type SessionCacheEfficiency struct {
	PromptTokens          int64             `json:"prompt_tokens"`
	UncachedTokens        int64             `json:"uncached_tokens"`
	CacheReadTokens       int64             `json:"cache_read_tokens"`
	HitRatePct            *float64          `json:"hit_rate_pct"`
	ActiveUncachedTokens  int64             `json:"active_uncached_tokens"`
	StartupUncachedTokens int64             `json:"startup_uncached_tokens"`
	ColdReloadTokens      int64             `json:"cold_reload_tokens"`
	ColdReloadEvents      int               `json:"cold_reload_events"`
	ColdReloadSharePct    *float64          `json:"cold_reload_share_pct"`
	GapActive             CacheGapBucket    `json:"gap_active"`
	Gap5to30m             CacheGapBucket    `json:"gap_5_30m"`
	Gap30to60m            CacheGapBucket    `json:"gap_30_60m"`
	GapOver60m            CacheGapBucket    `json:"gap_over_60m"`
	Marks                 []CacheMinuteMark `json:"-"`
}

type CacheMinuteMark struct {
	Minute time.Time
	Kind   UsageMinuteEventKind
}

type ToolCacheEfficiency struct {
	Tool                  string         `json:"tool"`
	Provider              string         `json:"provider"`
	Sessions              int            `json:"sessions"`
	ColdReloadSessions    int            `json:"cold_reload_sessions"`
	PromptTokens          int64          `json:"prompt_tokens"`
	UncachedTokens        int64          `json:"uncached_tokens"`
	CacheReadTokens       int64          `json:"cache_read_tokens"`
	HitRatePct            *float64       `json:"hit_rate_pct"`
	ActiveUncachedTokens  int64          `json:"active_uncached_tokens"`
	StartupUncachedTokens int64          `json:"startup_uncached_tokens"`
	ColdReloadTokens      int64          `json:"cold_reload_tokens"`
	ColdReloadEvents      int            `json:"cold_reload_events"`
	ColdReloadSharePct    *float64       `json:"cold_reload_share_pct"`
	GapActive             CacheGapBucket `json:"gap_active"`
	Gap5to30m             CacheGapBucket `json:"gap_5_30m"`
	Gap30to60m            CacheGapBucket `json:"gap_30_60m"`
	GapOver60m            CacheGapBucket `json:"gap_over_60m"`
}

type ToolCacheEfficiencyInput struct {
	Tool       string
	Provider   string
	Efficiency *SessionCacheEfficiency
}

type coldReloadCandidate struct {
	Minute      time.Time
	Active      bool
	Uncached    int64
	CacheRead   int64
	PromptTotal int64
}

func pct1(v float64) *float64 {
	r := math.Round(v*10) / 10
	return &r
}

func hitRatePct(cacheRead, promptTotal int64) *float64 {
	if promptTotal <= 0 {
		return nil
	}
	return pct1(float64(cacheRead) / float64(promptTotal) * 100)
}

func bucketHitRate(b *CacheGapBucket) {
	b.HitRatePct = hitRatePct(b.CacheReadTokens, b.UncachedTokens+b.CacheReadTokens)
}

// The lookback before since is only read to know the gap that precedes the first in-window minute.
func ComputeSessionCacheEfficiency(startedAt, since, until time.Time, minutes []UsageCacheMinute) *SessionCacheEfficiency {
	sorted := make([]UsageCacheMinute, 0, len(minutes))
	for _, m := range minutes {
		if m.Input+m.CacheRead+m.CacheWrite > 0 {
			sorted = append(sorted, m)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Minute.Before(sorted[j].Minute) })

	eff := &SessionCacheEfficiency{}
	var (
		hasPrev         bool
		prevMinute      time.Time
		activeMinutes   int64
		activeUncached  int64
		activePrompt    int64
		activeCacheRead int64
		candidates      []coldReloadCandidate
	)
	for _, m := range sorted {
		uncached := m.Input + m.CacheWrite
		promptTotal := uncached + m.CacheRead
		if !m.Minute.Before(since) && m.Minute.Before(until) {
			classifyCacheMinute(eff, startedAt, m.Minute, prevMinute, hasPrev, uncached, m.CacheRead, promptTotal,
				&activeMinutes, &activeUncached, &activePrompt, &activeCacheRead, &candidates)
			eff.PromptTokens += promptTotal
			eff.UncachedTokens += uncached
			eff.CacheReadTokens += m.CacheRead
		}
		prevMinute, hasPrev = m.Minute, true
	}
	if eff.PromptTokens == 0 {
		return nil
	}

	activeUncachedPerMin := int64(0)
	if activeMinutes > 0 {
		activeUncachedPerMin = activeUncached / activeMinutes
	}
	threshold := coldHitThresholdFallback
	if activeMinutes >= 2 && activePrompt > 0 {
		activeHit := float64(activeCacheRead) / float64(activePrompt)
		threshold = math.Min(math.Max(activeHit-coldHitThresholdActivePad, coldHitThresholdMin), coldHitThresholdMax)
	}
	applyColdReloads(eff, candidates, activeUncachedPerMin, threshold)

	eff.HitRatePct = hitRatePct(eff.CacheReadTokens, eff.PromptTokens)
	bucketHitRate(&eff.GapActive)
	bucketHitRate(&eff.Gap5to30m)
	bucketHitRate(&eff.Gap30to60m)
	bucketHitRate(&eff.GapOver60m)
	if eff.UncachedTokens > 0 {
		eff.ColdReloadSharePct = pct1(float64(eff.ColdReloadTokens) / float64(eff.UncachedTokens) * 100)
	}
	return eff
}

func classifyCacheMinute(
	eff *SessionCacheEfficiency,
	startedAt, minute, prevMinute time.Time,
	hasPrev bool,
	uncached, cacheRead, promptTotal int64,
	activeMinutes, activeUncached, activePrompt, activeCacheRead *int64,
	candidates *[]coldReloadCandidate,
) {
	bucket := &eff.GapOver60m
	switch {
	case !hasPrev:
		if !startedAt.IsZero() && minute.Sub(startedAt) >= -time.Minute && minute.Sub(startedAt) <= CacheActiveGapMax {
			eff.StartupUncachedTokens += uncached
			return
		}
	case minute.Sub(prevMinute) <= CacheActiveGapMax:
		bucket = &eff.GapActive
		*activeMinutes++
		*activeUncached += uncached
		*activePrompt += promptTotal
		*activeCacheRead += cacheRead
		eff.ActiveUncachedTokens += uncached
	case minute.Sub(prevMinute) <= CacheGapShortMax:
		bucket = &eff.Gap5to30m
	case minute.Sub(prevMinute) <= CacheGapMediumMax:
		bucket = &eff.Gap30to60m
	}
	*candidates = append(*candidates, coldReloadCandidate{
		Minute: minute, Active: bucket == &eff.GapActive,
		Uncached: uncached, CacheRead: cacheRead, PromptTotal: promptTotal,
	})
	bucket.Events++
	bucket.UncachedTokens += uncached
	bucket.CacheReadTokens += cacheRead
}

func applyColdReloads(eff *SessionCacheEfficiency, candidates []coldReloadCandidate, activeUncachedPerMin int64, threshold float64) {
	for _, c := range candidates {
		hitRate := 1.0
		if c.PromptTotal > 0 {
			hitRate = float64(c.CacheRead) / float64(c.PromptTotal)
		}
		excess := c.Uncached - activeUncachedPerMin
		if hitRate >= threshold || excess < CacheColdReloadMinExcess {
			continue
		}
		if c.Active {
			eff.Marks = append(eff.Marks, CacheMinuteMark{Minute: c.Minute, Kind: apiv3.UsageMinuteEventCacheLoss})
			continue
		}
		eff.ColdReloadTokens += excess
		eff.ColdReloadEvents++
		eff.Marks = append(eff.Marks, CacheMinuteMark{Minute: c.Minute, Kind: apiv3.UsageMinuteEventColdReload})
	}
}

// Every percentage is recomputed on the summed counters, never averaged.
// It never returns nil.
func AggregateToolCacheEfficiency(inputs []ToolCacheEfficiencyInput) []ToolCacheEfficiency {
	type toolKey struct {
		tool     string
		provider string
	}
	acc := make(map[toolKey]*ToolCacheEfficiency)
	for _, in := range inputs {
		if in.Efficiency == nil {
			continue
		}
		k := toolKey{tool: in.Tool, provider: in.Provider}
		t, ok := acc[k]
		if !ok {
			t = &ToolCacheEfficiency{Tool: in.Tool, Provider: in.Provider}
			acc[k] = t
		}
		e := in.Efficiency
		t.Sessions++
		if e.ColdReloadEvents > 0 {
			t.ColdReloadSessions++
		}
		t.PromptTokens += e.PromptTokens
		t.UncachedTokens += e.UncachedTokens
		t.CacheReadTokens += e.CacheReadTokens
		t.ActiveUncachedTokens += e.ActiveUncachedTokens
		t.StartupUncachedTokens += e.StartupUncachedTokens
		t.ColdReloadTokens += e.ColdReloadTokens
		t.ColdReloadEvents += e.ColdReloadEvents
		mergeCacheGapBucket(&t.GapActive, e.GapActive)
		mergeCacheGapBucket(&t.Gap5to30m, e.Gap5to30m)
		mergeCacheGapBucket(&t.Gap30to60m, e.Gap30to60m)
		mergeCacheGapBucket(&t.GapOver60m, e.GapOver60m)
	}
	out := make([]ToolCacheEfficiency, 0, len(acc))
	for _, t := range acc {
		t.HitRatePct = hitRatePct(t.CacheReadTokens, t.PromptTokens)
		bucketHitRate(&t.GapActive)
		bucketHitRate(&t.Gap5to30m)
		bucketHitRate(&t.Gap30to60m)
		bucketHitRate(&t.GapOver60m)
		if t.UncachedTokens > 0 {
			t.ColdReloadSharePct = pct1(float64(t.ColdReloadTokens) / float64(t.UncachedTokens) * 100)
		}
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ColdReloadTokens != out[j].ColdReloadTokens {
			return out[i].ColdReloadTokens > out[j].ColdReloadTokens
		}
		if out[i].UncachedTokens != out[j].UncachedTokens {
			return out[i].UncachedTokens > out[j].UncachedTokens
		}
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].Provider < out[j].Provider
	})
	return out
}

func mergeCacheGapBucket(dst *CacheGapBucket, src CacheGapBucket) {
	dst.Events += src.Events
	dst.UncachedTokens += src.UncachedTokens
	dst.CacheReadTokens += src.CacheReadTokens
}
