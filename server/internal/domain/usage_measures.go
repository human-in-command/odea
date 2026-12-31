package domain

import (
	"sort"

	"odea/shared/apiv3"
)

// Unreported measures remain nil (never 0).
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

func usageBarActive(m apiv3.UsageMeasureTotals) bool {
	if m.Calls != nil {
		return *m.Calls >= 1
	}
	for _, v := range []*int64{m.Input, m.CacheWrite, m.CacheRead, m.Output} {
		if v != nil && *v > 0 {
			return true
		}
	}
	return false
}

// Idle intervals are skipped: nights must not pull the median to zero.
func ComputeUsageBarMedians(bars []apiv3.UsageRhythmBar) apiv3.UsageMeasureMedians {
	var calls, in, cw, cr, out []int64
	for _, b := range bars {
		if !usageBarActive(b.Measures) {
			continue
		}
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

// An agent session with unknown spaces sees nothing, so a transient lookup error never widens access.
// An agent pinned to specific spaces never sees a session that belongs exclusively to another space.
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
		// Only a known-empty set may see everything; a non-empty set whose
		// keys are all invalid is not a grant.
		return len(callerSpaces.Keys) == 0
	}
	for _, k := range validKeys {
		if SpaceSetVisible(targetSpaces, k) {
			return true
		}
	}
	return false
}
