package operations

import (
	"math"
	"testing"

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
