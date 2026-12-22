package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// scrapeMetrics renders the registry the way /metrics serves it.
func scrapeMetrics(m *Metrics) string {
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func TestWorkerTickHistogramRendersOneSeriesPerLoop(t *testing.T) {
	t.Parallel()

	m := NewMetrics(nil)
	m.ObserveWorkerTick("sweeper", 2*time.Second)
	m.ObserveWorkerTick("wakeups", 5*time.Millisecond)
	out := scrapeMetrics(m)

	for _, want := range []string{
		"# TYPE odea_worker_tick_duration_seconds histogram",
		`odea_worker_tick_duration_seconds_bucket{loop="sweeper",le="1"} 0`,
		`odea_worker_tick_duration_seconds_bucket{loop="sweeper",le="2.5"} 1`,
		`odea_worker_tick_duration_seconds_bucket{loop="sweeper",le="+Inf"} 1`,
		`odea_worker_tick_duration_seconds_count{loop="sweeper"} 1`,
		`odea_worker_tick_duration_seconds_bucket{loop="wakeups",le="0.005"} 1`,
		`odea_worker_tick_duration_seconds_count{loop="wakeups"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestWorkerTickHistogramHasLoopAsOnlyLabel(t *testing.T) {
	t.Parallel()

	m := NewMetrics(nil)
	m.ObserveWorkerTick("warm_hibernate", 300*time.Millisecond)
	for _, line := range strings.Split(scrapeMetrics(m), "\n") {
		if !strings.HasPrefix(line, "odea_worker_tick_duration_seconds") {
			continue
		}
		open, closing := strings.Index(line, "{"), strings.Index(line, "}")
		if open < 0 || closing < open {
			t.Fatalf("series without labels: %q", line)
		}
		for _, pair := range strings.Split(line[open+1:closing], ",") {
			name, _, _ := strings.Cut(pair, "=")
			if name != "loop" && name != "le" {
				t.Fatalf("label %q is not allowed on %q", name, line)
			}
		}
	}
}

func TestWorkerTickFamilyIsListedBeforeFirstTick(t *testing.T) {
	t.Parallel()

	out := scrapeMetrics(NewMetrics(nil))
	if !strings.Contains(out, "# TYPE odea_worker_tick_duration_seconds histogram") {
		t.Fatalf("family missing before any tick:\n%s", out)
	}
}

func TestObserveWorkerTickOnNilMetricsIsNoOp(t *testing.T) {
	t.Parallel()

	var m *Metrics
	m.ObserveWorkerTick("sweeper", time.Second)
}
