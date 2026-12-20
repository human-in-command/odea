package domain

import (
	"sort"

	"odea/shared/apiv3"
)

// NewUsageMeasureTotals builds a UsageMeasureTotals from raw counters and
// reporting flags. Unreported measures remain nil (never 0); total_input is
// computed only when both input and cache_write are reported.
func NewUsageMeasureTotals(in, out, cr, cw int64, cwReported bool, calls int64, callsReported bool) apiv3.UsageMeasureTotals {
	inVal := in
	outVal := out
	crVal := cr
	m := apiv3.UsageMeasureTotals{
		Input:     &inVal,
		CacheRead: &crVal,
		Output:    &outVal,
	}
	if callsReported {
		cVal := calls
		m.Calls = &cVal
	}
	if cwReported {
		cwVal := cw
		ti := in + cw
		m.CacheWrite = &cwVal
		m.TotalInput = &ti
	} else {
		m.TotalInputPartial = true
	}
	return m
}

type measureAcc struct {
	sum          int64
	knownCount   int
	unknownCount int
	anyPartial   bool
}

func (a *measureAcc) add(val *int64, partial bool) {
	if val != nil {
		a.sum += *val
		a.knownCount++
	} else {
		a.unknownCount++
	}
	if partial {
		a.anyPartial = true
	}
}

func (a measureAcc) result() (*int64, bool) {
	if a.knownCount == 0 {
		return nil, a.anyPartial
	}
	v := a.sum
	return &v, a.anyPartial || a.unknownCount > 0
}

// SumUsageMeasures sums a slice of UsageMeasureTotals while preserving partial
// knowledge: a measure is nil only when zero sources report it, and when
// reported and unreported sources are mixed, the known sum is kept with its
// matching *_partial flag set to true.
func SumUsageMeasures(items []apiv3.UsageMeasureTotals) apiv3.UsageMeasureTotals {
	if len(items) == 0 {
		return apiv3.UsageMeasureTotals{}
	}
	var calls, in, cw, cr, out, totalIn measureAcc
	for _, it := range items {
		calls.add(it.Calls, it.CallsPartial)
		in.add(it.Input, it.InputPartial)
		cw.add(it.CacheWrite, it.CacheWritePartial)
		cr.add(it.CacheRead, it.CacheReadPartial)
		out.add(it.Output, it.OutputPartial)
		totalIn.add(it.TotalInput, it.TotalInputPartial)
	}
	var res apiv3.UsageMeasureTotals
	res.Calls, res.CallsPartial = calls.result()
	res.Input, res.InputPartial = in.result()
	res.CacheWrite, res.CacheWritePartial = cw.result()
	res.CacheRead, res.CacheReadPartial = cr.result()
	res.Output, res.OutputPartial = out.result()
	res.TotalInput, res.TotalInputPartial = totalIn.result()
	return res
}

// UsageMeasureValue returns the pointer and partiality flag for one canonical
// metric in m.
func UsageMeasureValue(m apiv3.UsageMeasureTotals, metric apiv3.UsageMetric) (*int64, bool) {
	switch metric {
	case apiv3.UsageMetricCalls:
		return m.Calls, m.CallsPartial
	case apiv3.UsageMetricInput:
		return m.Input, m.InputPartial
	case apiv3.UsageMetricCacheWrite:
		return m.CacheWrite, m.CacheWritePartial
	case apiv3.UsageMetricCacheRead:
		return m.CacheRead, m.CacheReadPartial
	case apiv3.UsageMetricOutput:
		return m.Output, m.OutputPartial
	default:
		return nil, false
	}
}

// ComputeUsageBarMedians computes the per-interval median across bars for each
// of the five canonical measures, ignoring intervals where that measure is nil.
// When no interval reports a measure, its median is nil.
func ComputeUsageBarMedians(bars []apiv3.UsageRhythmBar) apiv3.UsageMeasureMedians {
	var calls, in, cw, cr, out []int64
	for _, b := range bars {
		if b.Measures.Calls != nil {
			calls = append(calls, *b.Measures.Calls)
		}
		if b.Measures.Input != nil {
			in = append(in, *b.Measures.Input)
		}
		if b.Measures.CacheWrite != nil {
			cw = append(cw, *b.Measures.CacheWrite)
		}
		if b.Measures.CacheRead != nil {
			cr = append(cr, *b.Measures.CacheRead)
		}
		if b.Measures.Output != nil {
			out = append(out, *b.Measures.Output)
		}
	}
	return apiv3.UsageMeasureMedians{
		Calls:      medianInt64(calls),
		Input:      medianInt64(in),
		CacheWrite: medianInt64(cw),
		CacheRead:  medianInt64(cr),
		Output:     medianInt64(out),
	}
}

func medianInt64(vals []int64) *float64 {
	n := len(vals)
	if n == 0 {
		return nil
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
	var med float64
	if n%2 == 1 {
		med = float64(vals[n/2])
	} else {
		med = float64(vals[n/2-1]+vals[n/2]) / 2.0
	}
	return &med
}

// UsageSessionVisibleToActor enforces space visibility for usage reads.
// Operators see every session visible under contextMode. Agent sessions are
// additionally bounded to their own space set when pinned to specific spaces,
// so an agent never sees sessions belonging exclusively to another space.
// callerKnown tells a caller whose spaces were resolved (possibly none) from
// one whose spaces are unknown (lookup failed or absent): an agent session
// with unknown spaces sees nothing, so a transient error never widens access.
func UsageSessionVisibleToActor(actor Actor, callerSpaces SpaceSet, callerKnown bool, targetSpaces SpaceSet, contextMode string) bool {
	if !SpaceSetVisible(targetSpaces, contextMode) {
		return false
	}
	if actor.Kind != ActorSession {
		return true
	}
	if !callerKnown {
		return false
	}
	if callerSpaces.AllSpaces {
		return true
	}
	var validKeys []string
	for _, raw := range callerSpaces.Keys {
		if k, ok := NormalizeSpaceKey(raw); ok {
			validKeys = append(validKeys, k)
		}
	}
	if len(validKeys) == 0 {
		return true
	}
	for _, k := range validKeys {
		if SpaceSetVisible(targetSpaces, k) {
			return true
		}
	}
	return false
}
