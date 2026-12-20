package domain

import (
	"regexp"
	"sort"
	"strings"

	"odea/shared/apiv3"
)

// An identifier format (the level a model id ends with), not a rule by model name.
var usageModelEffortSuffixRE = regexp.MustCompile(`(?i)-(low|medium|high|xhigh|max)$`)

const maxUsageReasoningLen = 40

// BaseModelID strips a trailing reasoning effort suffix ("-low", "-medium",
// "-high", "-xhigh", "-max") from a model identifier while preserving other
// model suffixes such as "-fast".
func BaseModelID(model string) string {
	s := strings.TrimSpace(model)
	if s == "" {
		return ""
	}
	return usageModelEffortSuffixRE.ReplaceAllString(s, "")
}

// ModelEffortSuffix returns the lowercase reasoning effort encoded as a suffix
// of a model identifier, or "" when none is present.
func ModelEffortSuffix(model string) string {
	m := usageModelEffortSuffixRE.FindStringSubmatch(strings.TrimSpace(model))
	if len(m) < 2 {
		return ""
	}
	return strings.ToLower(m[1])
}

// NormalizeUsageReasoning trims, lowercases and bounds a reasoning effort slug
// to the storage constraint (max 40 runes). Empty input returns "".
func NormalizeUsageReasoning(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if r := []rune(s); len(r) > maxUsageReasoningLen {
		s = string(r[:maxUsageReasoningLen])
	}
	return s
}

// EffectiveMinuteReasoning resolves the reasoning level in force for a minute
// of usage: the minute's own recorded reasoning wins; minutes recorded before
// per-minute tracking fall back to the session's current reasoning, then to any
// effort suffix carried by the model identifier.
func EffectiveMinuteReasoning(minuteReasoning, sessionReasoning, model string) string {
	if r := NormalizeUsageReasoning(minuteReasoning); r != "" {
		return r
	}
	if r := NormalizeUsageReasoning(sessionReasoning); r != "" {
		return r
	}
	return ModelEffortSuffix(model)
}

// ReasoningRank returns the relative order of a reasoning effort (1=low..5=max),
// or 0 when unknown.
func ReasoningRank(level string) int {
	return effortOrder[NormalizeUsageReasoning(level)]
}

// MatchesReasoningFilter reports whether level satisfies filter:
//   - "" matches everything;
//   - ">level" matches levels strictly above level (e.g. ">medium" -> high, xhigh, max);
//   - ">=level" matches level and everything above it;
//   - otherwise exact normalized equality.
func MatchesReasoningFilter(level, filter string) bool {
	f := strings.ToLower(strings.TrimSpace(filter))
	if f == "" {
		return true
	}
	if strings.HasPrefix(f, ">=") {
		threshold := ReasoningRank(f[2:])
		rank := ReasoningRank(level)
		return threshold > 0 && rank >= threshold
	}
	if strings.HasPrefix(f, ">") {
		threshold := ReasoningRank(f[1:])
		rank := ReasoningRank(level)
		return threshold > 0 && rank > threshold
	}
	return NormalizeUsageReasoning(level) == NormalizeUsageReasoning(f)
}

// UsageMinuteSample holds aggregated counters for one (bar, reasoning) bucket
// of a session within a usage window.
type UsageMinuteSample struct {
	Bar                int64
	Reasoning          string
	Input              int64
	Output             int64
	CacheRead          int64
	CacheWrite         int64
	CacheWriteReported bool
	Requests           int64
	RequestsReported   bool
}

// UsageReasoningSlice aggregates one session's usage at a single reasoning
// level across a usage window, including per-bar token splits.
type UsageReasoningSlice struct {
	Reasoning         string             `json:"reasoning"`
	Tokens            int64              `json:"tokens"`
	Input             int64              `json:"input"`
	Output            int64              `json:"output"`
	CacheRead         int64              `json:"cache_read"`
	CacheWrite        int64              `json:"cache_write"`
	CacheWriteMeasure apiv3.MeasureState `json:"cache_write_measure"`
	Requests          int64              `json:"requests"`
	RequestsMeasure   apiv3.MeasureState `json:"requests_measure"`
	Bars              [][5]int64         `json:"bars"`
}

// MergeUsageBars sums token counters across all reasoning levels per bar and
// returns non-empty bars sorted by bar index ascending.
func MergeUsageBars(samples []UsageMinuteSample) [][5]int64 {
	byBar := make(map[int64][5]int64)
	for _, s := range samples {
		tok := s.Input + s.Output + s.CacheRead + s.CacheWrite
		if tok <= 0 {
			continue
		}
		b := byBar[s.Bar]
		b[0] = s.Bar
		b[1] += s.Input
		b[2] += s.Output
		b[3] += s.CacheRead
		b[4] += s.CacheWrite
		byBar[s.Bar] = b
	}
	out := make([][5]int64, 0, len(byBar))
	for _, b := range byBar {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// BuildSessionReasoningSlices groups a session's minute/bar samples by their
// effective reasoning level (with fallback to sessionReasoning and model suffix
// for legacy minutes). Slices are ordered by descending tokens, then reasoning.
func BuildSessionReasoningSlices(samples []UsageMinuteSample, sessionReasoning, model string) []UsageReasoningSlice {
	type acc struct {
		slice      UsageReasoningSlice
		byBar      map[int64][5]int64
		cwReported bool
		rqReported bool
	}
	byReason := make(map[string]*acc)
	for _, s := range samples {
		cwRep := s.CacheWriteReported || s.CacheWrite > 0
		rqRep := s.RequestsReported || s.Requests > 0
		cw := int64(0)
		if cwRep {
			cw = s.CacheWrite
		}
		rq := int64(0)
		if rqRep {
			rq = s.Requests
		}
		tok := s.Input + s.Output + s.CacheRead + cw
		if tok <= 0 && rq <= 0 {
			continue
		}
		r := EffectiveMinuteReasoning(s.Reasoning, sessionReasoning, model)
		a, ok := byReason[r]
		if !ok {
			a = &acc{
				slice: UsageReasoningSlice{Reasoning: r},
				byBar: make(map[int64][5]int64),
			}
			byReason[r] = a
		}
		a.slice.Input += s.Input
		a.slice.Output += s.Output
		a.slice.CacheRead += s.CacheRead
		if cwRep {
			a.slice.CacheWrite += cw
			a.cwReported = true
		}
		a.slice.Tokens += tok
		if rqRep {
			a.slice.Requests += rq
			a.rqReported = true
		}
		if tok > 0 {
			b := a.byBar[s.Bar]
			b[0] = s.Bar
			b[1] += s.Input
			b[2] += s.Output
			b[3] += s.CacheRead
			b[4] += cw
			a.byBar[s.Bar] = b
		}
	}
	out := make([]UsageReasoningSlice, 0, len(byReason))
	for _, a := range byReason {
		bars := make([][5]int64, 0, len(a.byBar))
		for _, b := range a.byBar {
			bars = append(bars, b)
		}
		sort.Slice(bars, func(i, j int) bool { return bars[i][0] < bars[j][0] })
		a.slice.Bars = bars
		a.slice.CacheWriteMeasure = apiv3.MeasureStateOf(a.cwReported)
		a.slice.RequestsMeasure = apiv3.MeasureStateOf(a.rqReported)
		out = append(out, a.slice)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Reasoning < out[j].Reasoning
	})
	return out
}

// UsageSessionModelInput feeds one session into BuildModelReasoningBreakdown.
type UsageSessionModelInput struct {
	Model            string
	SessionReasoning string
	Slices           []UsageReasoningSlice
	TotalTokens      int64
	TotalRequests    int64
	RequestsReported bool
}

// UsageModelBreakdown is one line of the model x reasoning breakdown.
type UsageModelBreakdown struct {
	Name            string             `json:"name"`
	Reasoning       string             `json:"reasoning,omitempty"`
	Sessions        int                `json:"sessions"`
	Tokens          int64              `json:"tokens"`
	Requests        int64              `json:"requests"`
	RequestsMeasure apiv3.MeasureState `json:"requests_measure"`
}

// BuildModelReasoningBreakdown aggregates usage by (base model, reasoning).
// A model used at two reasoning levels yields two entries, and a session that
// switched reasoning mid-window contributes each part to its respective line.
func BuildModelReasoningBreakdown(sessions []UsageSessionModelInput, limit int) []UsageModelBreakdown {
	type key struct {
		model     string
		reasoning string
	}
	type acc struct {
		entry       UsageModelBreakdown
		reqReported bool
	}
	agg := make(map[key]*acc)
	add := func(model, reasoning string, tok, req int64, reqRep bool) {
		k := key{model: model, reasoning: reasoning}
		a, ok := agg[k]
		if !ok {
			a = &acc{entry: UsageModelBreakdown{Name: model, Reasoning: reasoning}}
			agg[k] = a
		}
		a.entry.Sessions++
		a.entry.Tokens += tok
		if reqRep {
			a.entry.Requests += req
			a.reqReported = true
		}
	}
	for _, s := range sessions {
		base := BaseModelID(s.Model)
		if base == "" {
			base = "?"
		}
		if len(s.Slices) > 0 {
			for _, sl := range s.Slices {
				slRep := sl.RequestsMeasure == apiv3.MeasureMeasured || (sl.RequestsMeasure == "" && sl.Requests > 0)
				add(base, sl.Reasoning, sl.Tokens, sl.Requests, slRep)
			}
			continue
		}
		r := EffectiveMinuteReasoning("", s.SessionReasoning, s.Model)
		add(base, r, s.TotalTokens, s.TotalRequests, s.RequestsReported || s.TotalRequests > 0)
	}
	out := make([]UsageModelBreakdown, 0, len(agg))
	for _, a := range agg {
		a.entry.RequestsMeasure = apiv3.MeasureStateOf(a.reqReported)
		out = append(out, a.entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Reasoning < out[j].Reasoning
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
