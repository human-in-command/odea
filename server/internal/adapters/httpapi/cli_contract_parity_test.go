package httpapi

import (
	"encoding/json"
	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	machineshttp "odea/server/internal/adapters/httpapi/machines"
	orchestrationhttp "odea/server/internal/adapters/httpapi/orchestration"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"testing"
	"time"
)

func TestCLIContractSectionHeadingAndTitle(t *testing.T) {
	content := "## Architecture Overview\n\nShort summary paragraph."
	blk := domain.Block{
		ID:        42,
		DeckID:    7,
		ThreadID:  11,
		Position:  1,
		Round:     1,
		Type:      "section",
		Content:   &content,
		Version:   2,
		CreatedAt: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC),
	}
	got := contenthttp.BlockToJSON(blk)
	if httpx.DerefStrPtr(got.Heading) != "Architecture Overview" {
		t.Fatalf("heading=%v, want %q", httpx.DerefStrPtr(got.Heading), "Architecture Overview")
	}
	if httpx.DerefStrPtr(got.Title) != "Architecture Overview" {
		t.Fatalf("title=%v, want %q", httpx.DerefStrPtr(got.Title), "Architecture Overview")
	}
	if httpx.DerefStrPtr(got.Description) != "Short summary paragraph." {
		t.Fatalf("description=%v, want %q", httpx.DerefStrPtr(got.Description), "Short summary paragraph.")
	}
}

func TestCLIContractRequestStatusText(t *testing.T) {
	eta := 15
	res := "done cleanly"
	line := httpx.FormatRequestStatusLine("reviewer@host-a#abc", "done", &eta, &res)
	if line != "reviewer@host-a#abc: done (ETA 15m) — done cleanly" {
		t.Fatalf("unexpected status line: %q", line)
	}

}

func TestCLIContractCapabilitiesMetricsAgeAndMachinesModels(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 0, 30, 0, time.UTC)
	measured := now.Add(-12 * time.Second)
	model := "claude-sonnet-4-6"
	used := 50000
	maxCtx := 200000
	view, ok := httpx.BuildSessionMetricsView(now, httpx.SessionMetricsInput{
		Model:       &model,
		AgentType:   "claude-code",
		ContextUsed: &used,
		ContextMax:  &maxCtx,
		MeasuredAt:  &measured,
	}).(httpx.SessionMetricsMeasured)
	if !ok {
		t.Fatalf("expected measured metrics view, got nil")
	}
	if view.AgeS == nil || *view.AgeS != 12 {
		t.Fatalf("age_s=%v, want 12", view.AgeS)
	}

	declAny := map[string]any{
		"modeles": []any{
			map[string]any{"id": "claude-sonnet-4-6", "defaut": true, "fenetre": 200000},
			map[string]any{"id": "claude-opus-4-6", "defaut": false, "fenetre": 1000000},
		},
	}
	declBytes, err := json.Marshal(declAny)
	if err != nil {
		t.Fatal(err)
	}
	var decl map[string]json.RawMessage
	if err := json.Unmarshal(declBytes, &decl); err != nil {
		t.Fatal(err)
	}
	descs := machineshttp.NormalizeInstallationDeclarationModels(decl, "claude-code")
	var models []map[string]any
	if err := json.Unmarshal(decl["models"], &models); err != nil || len(models) != 2 {
		t.Fatalf("expected 2 normalized models, got %v", string(decl["models"]))
	}
	firstModel := models[0]
	if firstModel["default"] != true || firstModel["window"] != float64(200000) {
		t.Fatalf("unexpected normalized first model: %v", firstModel)
	}
	if _, exists := descs["claude-sonnet-4-6"]; !exists {
		t.Fatalf("expected model_descriptions entry for claude-sonnet-4-6, got %v", descs)
	}

	launchOut := orchestrationhttp.LaunchResultToJSON(orchestrationapp.LaunchSessionResult{
		Action:     domain.Action{ID: 77, State: "pending"},
		ChosenTool: "codex",
		ThreadID:   42,
	})
	if launchOut.Tool != "codex" || launchOut.Action.Tool == nil || *launchOut.Action.Tool != "codex" {
		t.Fatalf("expected tool=codex on top-level and action, got %v", launchOut)
	}
}
