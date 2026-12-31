package domain

import (
	"math"
	"sort"
	"time"
)

type QuotaReading struct {
	At          time.Time
	Utilization float64
	ResetsAt    *time.Time
}

const (
	QuotaFull          = "full"
	QuotaRunsOut       = "runs_out"
	QuotaLikelyRunsOut = "likely_runs_out"
	QuotaLikelyHolds   = "likely_holds"
	QuotaHolds         = "holds"
	QuotaUnknown       = "unknown"
)

type QuotaForecastPoint struct {
	At   time.Time
	Low  float64
	Mid  float64
	High float64
}

type QuotaForecast struct {
	Verdict      string
	FullAt       *time.Time
	FullEarliest *time.Time
	FullLatest   *time.Time
	RecentPace   float64
	UsualPace    float64
	Points       []QuotaForecastPoint
}

const QuotaStaleAfter = 3 * time.Hour

const (
	quotaRecentSpan    = 2 * time.Hour
	quotaUsualSpan     = 7 * 24 * time.Hour
	quotaIdleSpan      = 24 * time.Hour
	quotaRevertHours   = 4.0
	quotaWarmUp        = 6 * time.Hour
	quotaMinOrigins    = 24
	quotaSpansPerGoal  = 3
	quotaForecastSteps = 48
	quotaMarginLow     = 0.1
	quotaMarginHigh    = 0.9
)

// quotaBurn is the history of a quota unrolled into an ever-growing count of points
// burned: a reset does not bring it down.
type quotaBurn struct {
	at    []time.Time
	total []float64
}

func newQuotaBurn(readings []QuotaReading) quotaBurn {
	b := quotaBurn{at: make([]time.Time, 0, len(readings)), total: make([]float64, 0, len(readings))}
	sum := 0.0
	for i, r := range readings {
		if i > 0 {
			prev := readings[i-1].Utilization
			switch {
			case r.Utilization >= prev:
				sum += r.Utilization - prev
			case prev-r.Utilization > 1 && r.Utilization < prev/2:
				sum += r.Utilization
			}
		}
		b.at = append(b.at, r.At)
		b.total = append(b.total, sum)
	}
	return b
}

func (b quotaBurn) until(t time.Time) float64 {
	n := len(b.at)
	if n == 0 || !t.After(b.at[0]) {
		return 0
	}
	if !t.Before(b.at[n-1]) {
		return b.total[n-1]
	}
	i := sort.Search(n, func(k int) bool { return b.at[k].After(t) })
	span := b.at[i].Sub(b.at[i-1])
	if span <= 0 {
		return b.total[i]
	}
	return b.total[i-1] + (b.total[i]-b.total[i-1])*float64(t.Sub(b.at[i-1]))/float64(span)
}

func (b quotaBurn) paces(t time.Time) (recent, usual float64) {
	recent = (b.until(t) - b.until(t.Add(-quotaRecentSpan))) / quotaRecentSpan.Hours()
	from := t.Add(-quotaUsualSpan)
	if from.Before(b.at[0]) {
		from = b.at[0]
	}
	if h := t.Sub(from).Hours(); h > 0 {
		usual = (b.until(t) - b.until(from)) / h
	}
	return recent, usual
}

func expectedBurn(recent, usual, hours float64) float64 {
	burn := usual*hours + (recent-usual)*quotaRevertHours*(1-math.Exp(-hours/quotaRevertHours))
	return math.Max(0, burn)
}

func (b quotaBurn) atRest(t time.Time) bool {
	from := t.Add(-quotaIdleSpan)
	return !from.Before(b.at[0]) && b.until(from) == b.until(t)
}

// A quota at rest goes on resting: what it burned earlier in the week announces nothing.
func (b quotaBurn) expected(t time.Time, hours float64) float64 {
	recent, usual := b.paces(t)
	if b.atRest(t) {
		usual = 0
	}
	return expectedBurn(recent, usual, hours)
}

func burnScale(burn float64) float64 { return math.Sqrt(1 + burn) }

// Its margin is drawn from the misses this method would have made earlier on the same quota (8 out of 10 fall inside).
// It goes no further ahead than a third of the known history: when that is not enough to conclude, the verdict is unknown rather than invented.
func ForecastQuota(readings []QuotaReading, now time.Time) *QuotaForecast {
	last, done := lastReading(readings, now)
	if done || last == nil {
		return fullForecast(last)
	}
	b := newQuotaBurn(readings)
	known := last.At.Sub(b.at[0]) - quotaWarmUp
	goal := last.ResetsAt.Sub(last.At)
	reach := goal
	if most := known / quotaSpansPerGoal; most < reach {
		reach = most
	}
	recent, usual := b.paces(last.At)
	f := &QuotaForecast{Verdict: QuotaUnknown, RecentPace: recent, UsualPace: usual}
	if reach <= 0 {
		return f
	}
	f.Points = append(f.Points, QuotaForecastPoint{At: last.At, Low: last.Utilization, Mid: last.Utilization, High: last.Utilization})

	rounding := readingRounding(readings)
	step := reach / quotaForecastSteps
	if step < time.Minute {
		step = time.Minute
	}
	covered := false
	for ahead := step; ; ahead += step {
		if ahead >= reach-time.Second {
			ahead = reach
		}
		misses := pastMisses(b, last.At, ahead)
		if len(misses) < quotaMinOrigins {
			break
		}
		burn := b.expected(last.At, ahead.Hours())
		scale := burnScale(burn)
		prev := f.Points[len(f.Points)-1]
		p := QuotaForecastPoint{
			At:  last.At.Add(ahead),
			Mid: last.Utilization + burn,
			Low: last.Utilization + math.Max(0, burn+quantile(misses, quotaMarginLow)*scale),
			High: last.Utilization + rounding +
				math.Max(0, burn+quantile(misses, quotaMarginHigh)*scale),
		}
		p.Mid = math.Max(p.Mid, prev.Mid)
		p.Low = math.Min(math.Max(p.Low, prev.Low), p.Mid)
		p.High = math.Max(math.Max(p.High, prev.High), p.Mid)
		f.Points = append(f.Points, p)
		if ahead == reach {
			covered = reach == goal
			break
		}
	}
	f.conclude(covered)
	return f
}

func lastReading(readings []QuotaReading, now time.Time) (last *QuotaReading, full bool) {
	if len(readings) == 0 {
		return nil, false
	}
	last = &readings[len(readings)-1]
	if last.ResetsAt == nil || !last.ResetsAt.After(now) || now.Sub(last.At) > QuotaStaleAfter {
		return nil, false
	}
	return last, last.Utilization >= 100
}

func fullForecast(last *QuotaReading) *QuotaForecast {
	if last == nil {
		return nil
	}
	at := last.At
	return &QuotaForecast{Verdict: QuotaFull, FullAt: &at}
}

// readingRounding: a quota read in whole points may already stand half a point higher.
func readingRounding(readings []QuotaReading) float64 {
	for _, r := range readings {
		if r.Utilization != math.Trunc(r.Utilization) {
			return 0
		}
	}
	return 0.5
}

func (f *QuotaForecast) conclude(covered bool) {
	f.FullAt = crossing(f.Points, func(p QuotaForecastPoint) float64 { return p.Mid })
	f.FullEarliest = crossing(f.Points, func(p QuotaForecastPoint) float64 { return p.High })
	f.FullLatest = crossing(f.Points, func(p QuotaForecastPoint) float64 { return p.Low })
	switch {
	case f.FullLatest != nil:
		f.Verdict = QuotaRunsOut
	case f.FullAt != nil:
		f.Verdict = QuotaLikelyRunsOut
	case !covered:
		f.Points = nil
		f.FullEarliest = nil
	case f.FullEarliest != nil:
		f.Verdict = QuotaLikelyHolds
	default:
		f.Verdict = QuotaHolds
	}
}

// A quota at rest and one in use miss differently: only the hours like the present one count, when there are enough of them.
func pastMisses(b quotaBurn, end time.Time, ahead time.Duration) []float64 {
	var all, alike []float64
	rest := b.atRest(end)
	for t := b.at[0].Add(quotaWarmUp); !t.Add(ahead).After(end); t = t.Add(time.Hour) {
		burn := b.expected(t, ahead.Hours())
		miss := (b.until(t.Add(ahead)) - b.until(t) - burn) / burnScale(burn)
		all = append(all, miss)
		if b.atRest(t) == rest {
			alike = append(alike, miss)
		}
	}
	if len(alike) >= quotaMinOrigins {
		all = alike
	}
	sort.Float64s(all)
	return all
}

func quantile(sorted []float64, share float64) float64 {
	pos := share * float64(len(sorted)-1)
	low := int(pos)
	if low+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[low] + (sorted[low+1]-sorted[low])*(pos-float64(low))
}

func crossing(points []QuotaForecastPoint, value func(QuotaForecastPoint) float64) *time.Time {
	for i, p := range points {
		v := value(p)
		if v < 100 {
			continue
		}
		at := p.At
		if i > 0 {
			prev := value(points[i-1])
			if gap := v - prev; gap > 0 {
				back := time.Duration(float64(p.At.Sub(points[i-1].At)) * (v - 100) / gap)
				at = p.At.Add(-back)
			}
		}
		return &at
	}
	return nil
}

type UsageWindow struct {
	Name string
	Span time.Duration
	Step time.Duration
}

func (w UsageWindow) Bars() int { return int(w.Span / w.Step) }

var usageWindows = []UsageWindow{
	{Name: "15m", Span: 15 * time.Minute, Step: time.Minute},
	{Name: "1h", Span: time.Hour, Step: 2 * time.Minute},
	{Name: "5h", Span: 5 * time.Hour, Step: 10 * time.Minute},
	{Name: "24h", Span: 24 * time.Hour, Step: 30 * time.Minute},
	{Name: "7d", Span: 7 * 24 * time.Hour, Step: 4 * time.Hour},
	{Name: "30d", Span: 30 * 24 * time.Hour, Step: 12 * time.Hour},
	{Name: "90d", Span: 90 * 24 * time.Hour, Step: 24 * time.Hour},
}

func ParseUsageWindow(name string) UsageWindow {
	for _, w := range usageWindows {
		if w.Name == name {
			return w
		}
	}
	return ParseUsageWindow("24h")
}
