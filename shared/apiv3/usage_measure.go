package apiv3

import (
	"fmt"
	"strings"
)

// MeasureState says whether a usage counter (model calls or cache writes) was
// reported by the session's tool/provider or left unknown.
type MeasureState string

const (
	// MeasureMeasured: the tool/provider reports the counter; zero means none observed.
	MeasureMeasured MeasureState = "measured"
	// MeasureNotReported: the tool/provider never reported the counter; any stored
	// zero or omitted value says nothing and must not be read as zero.
	MeasureNotReported MeasureState = "not_reported"
)

// AllMeasureStates returns every valid MeasureState value.
func AllMeasureStates() []MeasureState {
	return []MeasureState{MeasureMeasured, MeasureNotReported}
}

// Valid reports whether s is in the closed list of MeasureState values.
func (s MeasureState) Valid() bool {
	return s == MeasureMeasured || s == MeasureNotReported
}

// MeasureStateOf converts a reported boolean into its closed-list MeasureState.
func MeasureStateOf(reported bool) MeasureState {
	if reported {
		return MeasureMeasured
	}
	return MeasureNotReported
}

// ParseMeasureState validates raw against the closed list of MeasureState values.
func ParseMeasureState(raw string) (MeasureState, error) {
	s := MeasureState(strings.ToLower(strings.TrimSpace(raw)))
	if !s.Valid() {
		return "", fmt.Errorf("unknown measure state %q (closed list: measured, not_reported)", raw)
	}
	return s, nil
}

// ActivityTokens is the wire payload of a session's cumulative token counters
// pushed by a connector on PUT /api/v3/connector/activity.
//
// CacheWrite, CacheWrite5m, CacheWrite1h, PromptTokens, PromptTokensPerCall,
// and Requests are optional pointers:
//   - non-nil (including 0): the tool/provider reports the counter (0 means none observed).
//   - nil (omitted in JSON): the tool/provider does not report the counter ("unknown").
//
// An older connector that does not know WithCacheWrite sends cache_write: 0;
// the server accepts an explicit 0 as reported and treats an omitted field as unknown.
type ActivityTokens struct {
	_                   struct{} `api:"name=TokensIn"`
	Input               *int64   `json:"input" api:"required,nonnull"`
	Output              *int64   `json:"output" api:"required,nonnull"`
	CacheRead           *int64   `json:"cache_read" api:"required,nonnull"`
	CacheWrite          *int64   `json:"cache_write,omitempty" api:"required,nonnull"`
	CacheWrite5m        *int64   `json:"cache_write_5m,omitempty"`
	CacheWrite1h        *int64   `json:"cache_write_1h,omitempty"`
	PromptTokens        *int64   `json:"prompt_tokens,omitempty" api:"hidden"`
	PromptTokensPerCall *int64   `json:"prompt_tokens_per_call,omitempty"`
	Requests            *int     `json:"requests,omitempty"`
}
