package httpx

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	metricStaleReception = 600 * time.Second
	metricStaleValue     = 3600 * time.Second
)

// DeclaredModelWindow aliases domain.DeclaredModelWindow.
type DeclaredModelWindow = domain.DeclaredModelWindow

// ResolvedWindow aliases domain.ResolvedWindow.
type ResolvedWindow = domain.ResolvedWindow

// ResolveContextWindow resolves a model context window via domain.ResolveContextWindow.
func ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	return domain.ResolveContextWindow(model, explicitMax, declared)
}

func normalizeMetricNature(raw string, agentType string) string {
	return string(domain.NormalizeMetricNature(raw, agentType))
}

func normalizeMetricState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "failed", "echec":
		return "failed"
	case "ok":
		return "ok"
	default:
		return "ok"
	}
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

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// SessionMetricsView aliases apiv3.SessionMetricsView so server and connector
// share the exact polymorphic metrics wire contract.
type SessionMetricsView = apiv3.SessionMetricsView

// SessionMetricsMeasured aliases apiv3.SessionMetricsMeasured.
type SessionMetricsMeasured = apiv3.SessionMetricsMeasured

type sessionMetricsFailed = apiv3.SessionMetricsFailed

// BuildSessionMetricsView returns the enriched metrics JSON object matching the UI contract,
// or nil when no measurement or failure has been recorded.
func BuildSessionMetricsView(now time.Time, in SessionMetricsInput) SessionMetricsView {
	state := normalizeMetricState(derefString(in.State))
	nature := normalizeMetricNature(derefString(in.Nature), in.AgentType)
	if state == "failed" {
		return sessionMetricsFailed{
			Model:      in.Model,
			Nature:     nature,
			State:      "failed",
			Reason:     in.Reason,
			MeasuredAt: NullableTimeStr(in.MeasuredAt),
		}
	}
	if in.MeasuredAt == nil && in.ContextUsed == nil && in.ContextMax == nil &&
		in.Nature == nil && in.State == nil && in.Reason == nil && in.InTurn == nil {
		return nil
	}

	win := ResolveContextWindow(derefString(in.Model), in.ContextMax, in.DeclaredModels)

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

	return SessionMetricsMeasured{
		Model:                 in.Model,
		Nature:                nature,
		State:                 state,
		Reason:                in.Reason,
		ContextUsed:           in.ContextUsed,
		ContextMax:            win.Value,
		ContextMaxSource:      NullableStrPtr(win.Source),
		ContextMaxReliability: NullableStrPtr(win.Reliability),
		ContextMaxNote:        NullableStrPtr(win.Note),
		Percent:               pct,
		InTurnMeasured:        in.InTurn,
		InTurn:                freshInTurn,
		MeasuredAt:            NullableTimeStr(in.MeasuredAt),
		MeasuredFor:           NullableTimeStr(in.MeasuredFor),
		AgeS:                  ageS,
		Stale:                 stale,
		ValueStale:            valueStale,
	}
}

type MachineToolKey struct {
	MachineID int64
	Tool      string
}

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

func ParseInstallationModelsFromCaps(capsRaw []byte) []DeclaredModelWindow {
	if len(capsRaw) == 0 {
		return nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(capsRaw, &root); err != nil || root == nil {
		return nil
	}
	if raw, ok := root["models"]; ok {
		return ParseDeclaredModelsJSON(raw)
	}
	if raw, ok := root["modeles"]; ok {
		return ParseDeclaredModelsJSON(raw)
	}
	return nil
}

func (rd *ReadModel) LoadInstallationDeclaredModels(ctx context.Context, machineIDs []int64) map[MachineToolKey][]DeclaredModelWindow {
	out := make(map[MachineToolKey][]DeclaredModelWindow)
	if rd.Sessions == nil || len(machineIDs) == 0 {
		return out
	}
	for _, row := range rd.Sessions.ListInstallationsDeclaredModels(ctx, machineIDs) {
		if parsed := ParseDeclaredModelsJSON(row.ModelsRaw); len(parsed) > 0 {
			out[MachineToolKey{MachineID: row.MachineID, Tool: row.Tool}] = parsed
		}
	}
	return out
}

func LookupDeclaredModelsForSession(m map[MachineToolKey][]DeclaredModelWindow, machineID int64, agentType string) []DeclaredModelWindow {
	if len(m) == 0 || machineID <= 0 {
		return nil
	}
	for _, toolKey := range domain.ToolAliases(agentType) {
		if list, ok := m[MachineToolKey{MachineID: machineID, Tool: toolKey}]; ok {
			return list
		}
	}
	return nil
}
