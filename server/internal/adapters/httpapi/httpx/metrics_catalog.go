package httpx

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// DeclaredModelWindow aliases domain.DeclaredModelWindow.
type DeclaredModelWindow = domain.DeclaredModelWindow

// ResolvedWindow aliases domain.ResolvedWindow.
type ResolvedWindow = domain.ResolvedWindow

// ResolveContextWindow resolves a model context window via domain.ResolveContextWindow.
func ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	return domain.ResolveContextWindow(model, explicitMax, declared)
}

// SessionMetricsInput aliases domain.SessionMetricsInput.
type SessionMetricsInput = domain.SessionMetricsInput

// SessionMetricsView aliases apiv3.SessionMetricsView so server and connector
// share the exact polymorphic metrics wire contract.
type SessionMetricsView = apiv3.SessionMetricsView

// SessionMetricsMeasured aliases apiv3.SessionMetricsMeasured.
type SessionMetricsMeasured = apiv3.SessionMetricsMeasured

// BuildSessionMetricsView builds the metrics object via domain.BuildSessionMetricsView.
func BuildSessionMetricsView(now time.Time, in SessionMetricsInput) SessionMetricsView {
	return domain.BuildSessionMetricsView(now, in)
}

type MachineToolKey struct {
	MachineID int64
	Tool      string
}

// ParseDeclaredModelsJSON reads declared models via domain.ParseDeclaredModelsJSON.
func ParseDeclaredModelsJSON(raw []byte) []DeclaredModelWindow {
	return domain.ParseDeclaredModelsJSON(raw)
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
