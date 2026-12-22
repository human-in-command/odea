package httpx

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

func TestLookupDeclaredModelsAndViewHelpers(t *testing.T) {
	declared := map[MachineToolKey][]DeclaredModelWindow{
		{MachineID: 7, Tool: "cursor"}:      {{ID: "m1", Window: 100_000}},
		{MachineID: 7, Tool: "claude-code"}: {{ID: "m2", Window: 200_000}},
	}
	if got := LookupDeclaredModelsForSession(declared, 7, "cursor-agent"); len(got) != 1 || got[0].ID != "m1" {
		t.Fatalf("cursor-agent alias lookup = %+v", got)
	}
	if got := LookupDeclaredModelsForSession(declared, 7, "claude"); len(got) != 1 || got[0].ID != "m2" {
		t.Fatalf("claude alias lookup = %+v", got)
	}
	if got := EngineFromAgentType("opencode"); got != "openrouter" {
		t.Fatalf("EngineFromAgentType(opencode) = %q, want openrouter", got)
	}
	if got := ToolFamilyName("cursor-agent"); got != "cursor" {
		t.Fatalf("ToolFamilyName(cursor-agent) = %q, want cursor", got)
	}
}

func TestBuildSessionMetricsViewPercentAndFlags(t *testing.T) {
	now := time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)
	freshAt := now.Add(-30 * time.Second)
	oldFor := now.Add(-2 * time.Hour)

	raw := BuildSessionMetricsView(now, SessionMetricsInput{
		Model:       strPtr("gemini-4-neon-medium"),
		AgentType:   "gemini",
		ContextUsed: intPtr(88_768),
		MeasuredAt:  &freshAt,
		MeasuredFor: &oldFor,
		InTurn:      boolPtr(true),
		DeclaredModels: []DeclaredModelWindow{
			{ID: "gemini-4-neon-medium", Window: 1_048_576},
		},
	})
	m, ok := raw.(SessionMetricsMeasured)
	if !ok {
		t.Fatalf("expected measured metrics view, got %T", raw)
	}
	if m.ContextMax == nil || *m.ContextMax != 1_048_576 {
		t.Fatalf("expected context_max 1048576, got %v", m.ContextMax)
	}
	if m.Percent == nil || *m.Percent != 8 {
		t.Fatalf("expected percent 8, got %v", m.Percent)
	}
	if DerefStrPtr(m.ContextMaxSource) != "connector" {
		t.Fatalf("expected context_max_source connector, got %v", m.ContextMaxSource)
	}
	if m.Stale != false {
		t.Fatalf("expected stale=false, got %v", m.Stale)
	}
	if m.ValueStale != true {
		t.Fatalf("expected value_stale=true for 2h-old measured_for, got %v", m.ValueStale)
	}
	if m.InTurn == nil || *m.InTurn != true {
		t.Fatalf("expected fresh in_turn=true, got %v", m.InTurn)
	}

	// Cumulative tool (cursor-agent) must never emit percent.
	cumRaw := BuildSessionMetricsView(now, SessionMetricsInput{
		Model:       strPtr("claude-opus-5-5"),
		AgentType:   "cursor-agent",
		ContextUsed: intPtr(500_000),
		MeasuredAt:  &freshAt,
	})
	cum, ok := cumRaw.(SessionMetricsMeasured)
	if !ok {
		t.Fatalf("expected measured metrics view, got %T", cumRaw)
	}
	if cum.Nature != "cumulative" || cum.Percent != nil {
		t.Fatalf("expected cumulative with nil percent, got %+v", cum)
	}

	// Failed metric returns failure shape with nil gauge fields.
	failRaw := BuildSessionMetricsView(now, SessionMetricsInput{
		Model:      strPtr("gemini-4-neon-medium"),
		AgentType:  "gemini",
		State:      strPtr("failed"),
		Reason:     strPtr("transcript unreadable"),
		MeasuredAt: &freshAt,
	})
	fail, ok := failRaw.(apiv3.SessionMetricsFailed)
	if !ok {
		t.Fatalf("expected failed metrics view, got %T", failRaw)
	}
	if fail.State != "failed" || fail.Percent != nil || fail.ContextUsed != nil {
		t.Fatalf("unexpected failed metrics view: %+v", fail)
	}
}

// TestSessionMetricsWireShapes pins the exact JSON keys of both metrics shapes:
// the measured one carries all seventeen keys, the failed one only the eight
// shared ones — the wire must not drift between them.
func TestSessionMetricsWireShapes(t *testing.T) {
	now := time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)
	measuredAt := now.Add(-30 * time.Second)
	used := 88_768
	maxCtx := 1_048_576

	measured := BuildSessionMetricsView(now, SessionMetricsInput{
		Model: strPtr("gemini-4-neon-medium"), AgentType: "gemini",
		ContextUsed: &used, ContextMax: &maxCtx, MeasuredAt: &measuredAt, InTurn: boolPtr(true),
	})
	mb, err := json.Marshal(measured)
	if err != nil {
		t.Fatalf("marshal measured: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(mb, &m); err != nil {
		t.Fatalf("unmarshal measured: %v", err)
	}
	wantMeasuredKeys := []string{
		"model", "nature", "state", "reason", "context_used", "context_max",
		"context_max_source", "context_max_reliability", "context_max_note",
		"percent", "in_turn_measured", "in_turn", "measured_at", "measured_for",
		"age_s", "stale", "value_stale",
	}
	if len(m) != len(wantMeasuredKeys) {
		t.Fatalf("measured shape has %d keys, want %d: %s", len(m), len(wantMeasuredKeys), mb)
	}
	for _, k := range wantMeasuredKeys {
		if _, ok := m[k]; !ok {
			t.Fatalf("measured shape missing key %q: %s", k, mb)
		}
	}

	failed := BuildSessionMetricsView(now, SessionMetricsInput{
		Model: strPtr("m"), AgentType: "gemini", State: strPtr("failed"), MeasuredAt: &measuredAt,
	})
	fb, err := json.Marshal(failed)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var f map[string]json.RawMessage
	if err := json.Unmarshal(fb, &f); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	wantFailedKeys := []string{"model", "nature", "state", "reason", "measured_at", "context_used", "context_max", "percent"}
	if len(f) != len(wantFailedKeys) {
		t.Fatalf("failed shape has %d keys, want %d: %s", len(f), len(wantFailedKeys), fb)
	}
	for _, k := range wantFailedKeys {
		if _, ok := f[k]; !ok {
			t.Fatalf("failed shape missing key %q: %s", k, fb)
		}
	}

	// A nil view encodes to null, like the former nil map value.
	if nb, _ := json.Marshal(BuildSessionMetricsView(now, SessionMetricsInput{})); string(nb) != "null" {
		t.Fatalf("empty metrics view = %s, want null", nb)
	}
}

func strPtr(s string) *string { return &s }

// TestBuildSessionMetricsViewContextMaxFromCatalog tests that when ContextMax is nil,
// the value is resolved from the model catalog and the provenance fields are populated.
func TestBuildSessionMetricsViewContextMaxFromCatalog(t *testing.T) {
	now := time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)
	measuredAt := now.Add(-30 * time.Second)
	used := 88_768

	raw := BuildSessionMetricsView(now, SessionMetricsInput{
		Model:       strPtr("gemini-2.5-pro"),
		AgentType:   "gemini",
		ContextUsed: &used,
		// ContextMax is nil → should be resolved from catalog
		MeasuredAt: &measuredAt,
		InTurn:     boolPtr(true),
	})
	m, ok := raw.(SessionMetricsMeasured)
	if !ok {
		t.Fatalf("expected measured metrics view, got %T", raw)
	}
	if m.ContextMax == nil || *m.ContextMax != 1_048_576 {
		t.Fatalf("expected context_max 1048576 from catalog, got %v", m.ContextMax)
	}
	if DerefStrPtr(m.ContextMaxSource) != "catalogue" {
		t.Fatalf("expected context_max_source catalogue, got %v", m.ContextMaxSource)
	}
	if DerefStrPtr(m.ContextMaxReliability) != "official" {
		t.Fatalf("expected context_max_reliability official, got %v", m.ContextMaxReliability)
	}
	if *m.ContextMaxNote == "" || !strings.Contains(*m.ContextMaxNote, "Gemini API") {
		t.Fatalf("expected context_max_note to contain catalog source, got %v", *m.ContextMaxNote)
	}
	if m.Percent == nil || *m.Percent != 8 {
		t.Fatalf("expected percent 8, got %v", m.Percent)
	}
}

// TestBuildSessionMetricsViewContextMaxDeclaredNeverOverwritten tests that a
// declared context_max from the connector is never overwritten by the catalog.
func TestBuildSessionMetricsViewContextMaxDeclaredNeverOverwritten(t *testing.T) {
	now := time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)
	measuredAt := now.Add(-30 * time.Second)
	used := 88_768
	declaredMax := 500_000

	raw := BuildSessionMetricsView(now, SessionMetricsInput{
		Model:       strPtr("gemini-2.5-pro"),
		AgentType:   "gemini",
		ContextMax:  &declaredMax,
		ContextUsed: &used,
		MeasuredAt:  &measuredAt,
		InTurn:      boolPtr(true),
		DeclaredModels: []DeclaredModelWindow{
			{ID: "gemini-2.5-pro", Window: 500_000},
		},
	})
	m, ok := raw.(SessionMetricsMeasured)
	if !ok {
		t.Fatalf("expected measured metrics view, got %T", raw)
	}
	if m.ContextMax == nil || *m.ContextMax != 500_000 {
		t.Fatalf("expected context_max 500000 (declared), got %v", m.ContextMax)
	}
	if DerefStrPtr(m.ContextMaxSource) != "adapter" {
		t.Fatalf("expected context_max_source adapter (declared), got %v", m.ContextMaxSource)
	}
	if m.Percent == nil || *m.Percent != 18 {
		t.Fatalf("expected percent 18 (88768/500000~17.8%% rounded), got %v", *m.Percent)
	}
}
