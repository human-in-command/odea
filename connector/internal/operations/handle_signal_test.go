package operations

import (
	"math"
	"testing"

	"odea/connector/internal/catalog"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestContextMetricBounds(t *testing.T) {
	t.Run("negative used omits ContextUsed and Percent", func(t *testing.T) {
		view := contextMetric(nil, &contract.Context{Used: -1, Max: 1000}, nil)
		m, ok := view.(apiv3.SessionMetricsMeasured)
		if !ok {
			t.Fatalf("got %T, want apiv3.SessionMetricsMeasured", view)
		}
		if m.ContextUsed != nil {
			t.Fatalf("ContextUsed = %d, want nil for negative Used", *m.ContextUsed)
		}
		if m.ContextMax == nil || *m.ContextMax != 1000 {
			t.Fatalf("ContextMax = %v, want 1000", m.ContextMax)
		}
		if m.Percent != nil {
			t.Fatalf("Percent = %d, want nil when ContextUsed is omitted", *m.Percent)
		}
	})

	t.Run("used above int limit omits ContextUsed and Percent", func(t *testing.T) {
		over := int64(math.MaxInt32) + 1
		view := contextMetricWithLimit(nil, &contract.Context{Used: over, Max: 1000}, nil, math.MaxInt32)
		m, ok := view.(apiv3.SessionMetricsMeasured)
		if !ok {
			t.Fatalf("got %T, want apiv3.SessionMetricsMeasured", view)
		}
		if m.ContextUsed != nil {
			t.Fatalf("ContextUsed = %d, want nil for Used > maxInt", *m.ContextUsed)
		}
		if m.ContextMax == nil || *m.ContextMax != 1000 {
			t.Fatalf("ContextMax = %v, want 1000", m.ContextMax)
		}
		if m.Percent != nil {
			t.Fatalf("Percent = %d, want nil when ContextUsed exceeds limit", *m.Percent)
		}
	})

	t.Run("window above int limit omits ContextMax and Percent", func(t *testing.T) {
		over := int64(math.MaxInt32) + 1
		view := contextMetricWithLimit(nil, &contract.Context{Used: 500, Max: over}, nil, math.MaxInt32)
		m, ok := view.(apiv3.SessionMetricsMeasured)
		if !ok {
			t.Fatalf("got %T, want apiv3.SessionMetricsMeasured", view)
		}
		if m.ContextUsed == nil || *m.ContextUsed != 500 {
			t.Fatalf("ContextUsed = %v, want 500", m.ContextUsed)
		}
		if m.ContextMax != nil {
			t.Fatalf("ContextMax = %d, want nil for Max > maxInt", *m.ContextMax)
		}
		if m.Percent != nil {
			t.Fatalf("Percent = %d, want nil when ContextMax exceeds limit", *m.Percent)
		}
	})

	t.Run("percentage overflow omits Percent while preserving ContextUsed and ContextMax", func(t *testing.T) {
		view := contextMetric(nil, &contract.Context{Used: math.MaxInt, Max: 1}, nil)
		m, ok := view.(apiv3.SessionMetricsMeasured)
		if !ok {
			t.Fatalf("got %T, want apiv3.SessionMetricsMeasured", view)
		}
		if m.ContextUsed == nil || *m.ContextUsed != math.MaxInt {
			t.Fatalf("ContextUsed = %v, want %d", m.ContextUsed, math.MaxInt)
		}
		if m.ContextMax == nil || *m.ContextMax != 1 {
			t.Fatalf("ContextMax = %v, want 1", m.ContextMax)
		}
		if m.Percent != nil {
			t.Fatalf("Percent = %d, want nil on overflow", *m.Percent)
		}
	})

	t.Run("valid values in bounds populate ContextUsed ContextMax and Percent", func(t *testing.T) {
		view := contextMetric(nil, &contract.Context{Used: 250, Max: 1000}, nil)
		m, ok := view.(apiv3.SessionMetricsMeasured)
		if !ok {
			t.Fatalf("got %T, want apiv3.SessionMetricsMeasured", view)
		}
		if m.ContextUsed == nil || *m.ContextUsed != 250 {
			t.Fatalf("ContextUsed = %v, want 250", m.ContextUsed)
		}
		if m.ContextMax == nil || *m.ContextMax != 1000 {
			t.Fatalf("ContextMax = %v, want 1000", m.ContextMax)
		}
		if m.Percent == nil || *m.Percent != 25 {
			t.Fatalf("Percent = %v, want 25", m.Percent)
		}
	})
}

type fakeCatalogTool struct {
	models []contract.CatalogModel
	model  string
}

func (f *fakeCatalogTool) Name() string                                        { return "fake" }
func (f *fakeCatalogTool) ShortName() string                                   { return "fake" }
func (f *fakeCatalogTool) Label() string                                       { return "Fake" }
func (f *fakeCatalogTool) DetectInstallation() (*contract.Installation, error) { return nil, nil }
func (f *fakeCatalogTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (f *fakeCatalogTool) Version(*contract.LocalSession) string            { return "1.0" }
func (f *fakeCatalogTool) CatalogModels() []contract.CatalogModel           { return f.models }
func (f *fakeCatalogTool) ReadModel(*contract.LocalSession) (string, error) { return f.model, nil }
func (f *fakeCatalogTool) ReadModelCondition(*contract.LocalSession) string { return "" }

func TestContextWindowOfUsesCatalogReader(t *testing.T) {
	snap := catalog.NewSnapshot(apiv3.ModelCatalogResponse{
		Version: "v1",
		WindowSuffixes: map[string]apiv3.CatalogContextWindow{
			"[1m]": {Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
		},
		Families: []apiv3.CatalogModelFamily{
			{
				ID:            "gemini-4",
				Prefix:        "gemini-4-",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
		},
		Models: map[string]apiv3.CatalogModel{
			"claude-opus-5-5": {
				Aliases:       []string{"claude-opus-5.5"},
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"claude-opus-4-5-20251101": {
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 200_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
		},
	})

	tool := &fakeCatalogTool{
		models: []contract.CatalogModel{
			{ID: "claude-opus-4-5-20251101", Window: 250_000}, // host/config override
		},
	}

	// Explicit adapter window wins first.
	if got := contextWindowOf(tool, "claude-opus-4-5-20251101", 300_000, snap); got != 300_000 {
		t.Fatalf("explicit window = %d, want 300000", got)
	}
	// Exact tool CatalogModels window takes precedence over catalog entry.
	if got := contextWindowOf(tool, "claude-opus-4-5-20251101", 0, snap); got != 250_000 {
		t.Fatalf("tool catalog window = %d, want 250000", got)
	}
	// [1m] window suffix resolves via CatalogReader.
	if got := contextWindowOf(tool, "claude-opus-4-5-20251101[1m]", 0, snap); got != 1_000_000 {
		t.Fatalf("[1m] suffix window = %d, want 1000000", got)
	}
	// Alias resolves via CatalogReader.
	if got := contextWindowOf(tool, "claude-opus-5.5", 0, snap); got != 1_000_000 {
		t.Fatalf("alias window = %d, want 1000000", got)
	}
	// Family prefix resolves via CatalogReader.
	if got := contextWindowOf(tool, "gemini-4-preview", 0, snap); got != 1_048_576 {
		t.Fatalf("family window = %d, want 1048576", got)
	}
	// contextMetricWithCatalog populates ContextMax and Percent from CatalogReader.
	tool.model = "claude-opus-4-5-20251101[1m]"
	view := contextMetricWithCatalog(tool, &contract.Context{Used: 250_000, Nature: contract.NatureFill}, &contract.LocalSession{}, math.MaxInt, snap)
	m, ok := view.(apiv3.SessionMetricsMeasured)
	if !ok || m.ContextMax == nil || *m.ContextMax != 1_000_000 || m.Percent == nil || *m.Percent != 25 {
		t.Fatalf("contextMetricWithCatalog = %+v", view)
	}
}
