package connector

import (
	"math"

	"odea/connector/internal/contract"
)

type MetricsView struct {
	ContextUsed *int64  `json:"context_used,omitempty"`
	ContextMax  *int64  `json:"context_max,omitempty"`
	Model       *string `json:"model,omitempty"`
	InTurn      *bool   `json:"in_turn,omitempty"`
	MeasuredFor *string `json:"measured_for,omitempty"`
	Reasoning   *string `json:"reasoning,omitempty"`
	Nature      *string `json:"nature,omitempty"`
	State       *string `json:"state,omitempty"`
	Reason      *string `json:"reason,omitempty"`
}

type ItemView struct {
	SessionID *int64  `json:"session_id"`
	Tool      string  `json:"tool"`
	Contract  int     `json:"contract"`
	Version   *string `json:"version"`
	OrderedCapabilities
	Metrics *MetricsView `json:"metrics"`
}

type Metrics struct {
	Model       *string
	ContextUsed *int64
	ContextMax  *int64
	InTurn      *bool
	MeasuredAt  *string
	// Served reasoning level (ZCode), which a session's successor takes up.
	Reasoning *string
	// The nature of the value (fill, or total: a total is not compared to a window). A failing
	// measurement is sent as failed with its reason, so that it shows instead of disappearing.
	Nature *string
	State  *string
	Reason *string
}

func (m *Metrics) empty() bool {
	return m == nil || (m.Model == nil && m.ContextUsed == nil && m.ContextMax == nil &&
		m.InTurn == nil && m.MeasuredAt == nil && m.Reasoning == nil &&
		m.Nature == nil && m.State == nil && m.Reason == nil)
}

func BoundReason(r string) string {
	if len([]rune(r)) <= 200 {
		return r
	}
	return string([]rune(r)[:200]) + "…"
}

func (m *Metrics) View() *MetricsView {
	if m == nil {
		return &MetricsView{}
	}
	return &MetricsView{
		ContextUsed: m.ContextUsed,
		ContextMax:  m.ContextMax,
		Model:       m.Model,
		InTurn:      m.InTurn,
		MeasuredFor: m.MeasuredAt,
		Reasoning:   m.Reasoning,
		Nature:      m.Nature,
		State:       m.State,
		Reason:      m.Reason,
	}
}

func egS(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func egI(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func egB(a, b *bool) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func MetricToSend(lastOne, fresh *Metrics, sinceS float64) bool {
	if fresh.empty() {
		return false
	}
	if lastOne.empty() {
		return true
	}
	if !egS(fresh.Model, lastOne.Model) || !egS(fresh.Reasoning, lastOne.Reasoning) || !egB(fresh.InTurn, lastOne.InTurn) ||
		!egI(fresh.ContextMax, lastOne.ContextMax) ||
		!egS(fresh.Nature, lastOne.Nature) || !egS(fresh.State, lastOne.State) ||
		!egS(fresh.Reason, lastOne.Reason) {
		return true
	}
	a, b := lastOne.ContextUsed, fresh.ContextUsed
	if (a == nil) != (b == nil) {
		return true
	}
	if a != nil {
		threshold := MetricAbsThreshold
		if fresh.ContextMax != nil && *fresh.ContextMax != 0 {
			threshold = MetricShareThreshold * float64(*fresh.ContextMax)
		}
		if math.Abs(float64(*b-*a)) >= threshold {
			return true
		}
	}
	return fresh.InTurn != nil && *fresh.InTurn && sinceS >= MetricReminderS
}

type Item struct {
	SessionID    *int64
	Tool         string
	Version      string
	Present      *OrderedMap[PresentCapability]
	Missing      *OrderedMap[string]
	MissingKinds *OrderedMap[string]
	Metrics      *Metrics
	Activity     *SessionActivity
}

func (e *Item) View() *ItemView {
	out := &ItemView{
		SessionID: e.SessionID,
		Tool:      e.Tool,
		Contract:  contract.CONTRACT,
		Version:   textOrNonePtr(e.Version),
		Metrics:   e.Metrics.View(),

		OrderedCapabilities: OrderedCapabilities{Present: e.Present, Missing: e.Missing},
	}
	if e.MissingKinds != nil && e.MissingKinds.Len() > 0 {
		out.MissingKinds = e.MissingKinds
	}
	return out
}

func ToRepeat(lastOne *Item, fresh *Item, sinceS float64) bool {
	if lastOne == nil || sinceS >= RepeatS {
		return true
	}
	if !orderedEqualJSON(lastOne.Present, fresh.Present) ||
		!orderedEqualJSON(lastOne.Missing, fresh.Missing) ||
		!orderedEqualJSON(lastOne.MissingKinds, fresh.MissingKinds) ||
		lastOne.Version != fresh.Version {
		return true
	}
	if fresh.Metrics.empty() {
		return false
	}
	var before *Metrics
	if !lastOne.Metrics.empty() {
		before = lastOne.Metrics
	}
	return MetricToSend(before, fresh.Metrics, sinceS)
}
