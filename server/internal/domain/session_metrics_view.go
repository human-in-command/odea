package domain

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// The one rule of the metrics object the screens show: thread detail, For you,
// the Sessions view and the pushed live values all build it here.

const (
	metricStaleReception = 600 * time.Second
	metricStaleValue     = 3600 * time.Second
)

// viewMetricState reads a stored metric state: anything but a failure is shown as measured.
func viewMetricState(raw *string) string {
	switch strings.ToLower(strings.TrimSpace(optionalValue(raw))) {
	case "failed", "echec":
		return "failed"
	default:
		return "ok"
	}
}

func optionalValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// wireTime is a date as written on the wire.
func wireTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

// SessionMetricsInput holds all inputs needed to build the enriched UI metrics object.
type SessionMetricsInput struct {
	Model          *string
	AgentType      string
	ContextUsed    *int
	ContextMax     *int
	Nature         *string
	State          *string
	Reason         *string
	MeasuredAt     *time.Time
	MeasuredFor    *time.Time
	EndedAt        *time.Time
	InTurn         *bool
	LastSeenAt     *time.Time
	DeclaredModels []DeclaredModelWindow
}

// BuildSessionMetricsView returns the enriched metrics JSON object matching the UI contract,
// or nil when no measurement or failure has been recorded.
func BuildSessionMetricsView(now time.Time, in SessionMetricsInput) apiv3.SessionMetricsView {
	state := viewMetricState(in.State)
	nature := string(NormalizeMetricNature(optionalValue(in.Nature), in.AgentType))
	if state == "failed" {
		return apiv3.SessionMetricsFailed{
			Model:      in.Model,
			Nature:     nature,
			State:      "failed",
			Reason:     in.Reason,
			MeasuredAt: wireTime(in.MeasuredAt),
		}
	}
	if in.MeasuredAt == nil && in.ContextUsed == nil && in.ContextMax == nil &&
		in.Nature == nil && in.State == nil && in.Reason == nil && in.InTurn == nil {
		return nil
	}

	win := ResolveContextWindow(optionalValue(in.Model), in.ContextMax, in.DeclaredModels)

	var pct *int
	if nature != "cumulative" && in.ContextUsed != nil && win.Value != nil && *win.Value > 0 {
		p := int(math.Round(100.0 * float64(*in.ContextUsed) / float64(*win.Value)))
		if p <= 100 {
			pct = &p
		}
	}

	var freshInTurn *bool
	if in.InTurn != nil {
		fresh := false
		if *in.InTurn {
			ref := in.MeasuredAt
			if ref == nil {
				ref = in.LastSeenAt
			}
			if ref != nil && now.Sub(*ref) <= InTurnBusyWindow {
				fresh = true
			}
		}
		freshInTurn = &fresh
	}

	stale := false
	var ageS *int
	if in.MeasuredAt != nil {
		secs := int(math.Round(now.Sub(*in.MeasuredAt).Seconds()))
		if secs < 0 {
			secs = 0
		}
		ageS = &secs
		if in.EndedAt == nil && now.Sub(*in.MeasuredAt) > metricStaleReception {
			stale = true
		}
	}

	valueRef := in.MeasuredFor
	if valueRef == nil {
		valueRef = in.MeasuredAt
	}
	valueStale := valueRef != nil && now.Sub(*valueRef) > metricStaleValue

	return apiv3.SessionMetricsMeasured{
		Model:                 in.Model,
		Nature:                nature,
		State:                 state,
		Reason:                in.Reason,
		ContextUsed:           in.ContextUsed,
		ContextMax:            win.Value,
		ContextMaxSource:      optionalText(win.Source),
		ContextMaxReliability: optionalText(win.Reliability),
		ContextMaxNote:        optionalText(win.Note),
		Percent:               pct,
		InTurnMeasured:        in.InTurn,
		InTurn:                freshInTurn,
		MeasuredAt:            wireTime(in.MeasuredAt),
		MeasuredFor:           wireTime(in.MeasuredFor),
		AgeS:                  ageS,
		Stale:                 stale,
		ValueStale:            valueStale,
	}
}

// ParseDeclaredModelsJSON reads the models an installation declares with their context window.
func ParseDeclaredModelsJSON(raw []byte) []DeclaredModelWindow {
	if len(raw) == 0 {
		return nil
	}
	var items []struct {
		ID           string `json:"id"`
		Window       int    `json:"window"`
		LegacyWindow int    `json:"fenetre"`
	}
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return nil
	}
	out := make([]DeclaredModelWindow, 0, len(items))
	for _, it := range items {
		w := it.Window
		if w <= 0 {
			w = it.LegacyWindow
		}
		if it.ID != "" && w > 0 {
			out = append(out, DeclaredModelWindow{ID: it.ID, Window: w})
		}
	}
	return out
}
