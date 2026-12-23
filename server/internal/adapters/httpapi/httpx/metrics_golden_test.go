package httpx

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"odea/server/internal/testgolden"
)

// renderMasked serves the exposition and masks what depends on the Go runtime.
func renderMasked(m *Metrics) []string {
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	lines := []string{fmt.Sprintf("status %d %s", rec.Code, rec.Header().Get("Content-Type"))}
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if strings.HasPrefix(line, "go_") {
			name, _, _ := strings.Cut(line, " ")
			line = name + " <runtime>"
		}
		lines = append(lines, strings.ReplaceAll(line, runtime.Version(), "<go>"))
	}
	return lines
}

func TestMetricsExpositionGolden(t *testing.T) {
	t.Parallel()
	filled := NewMetrics(func() DBPoolStats { return DBPoolStats{AcquiredConns: 1, IdleConns: 2, TotalConns: 3} })
	filled.SetBuildInfo("1.2.3", "abc")
	for _, r := range []struct {
		method, route, path string
		status              int
		d                   time.Duration
	}{
		{"POST", "/b", "/api/v3/threads/1", 500, 3 * time.Second},
		{"GET", "/b", "/api/v3/threads/1", 404, 20 * time.Millisecond},
		{"GET", "/b", "/api/v3/threads/1", 200, -time.Second},
		{"GET", "/a", "", 302, 20 * time.Second},
		{"GET", "", "/healthz", 101, time.Millisecond},
	} {
		filled.Observe(r.method, r.route, r.path, r.status, r.d)
	}
	for _, kind := range []string{"js_unhandled_rejection", "js_error", "nope"} {
		filled.IncUIJSError(kind)
	}
	filled.IncConnectorIncident("zzz", "zzz")
	filled.IncConnectorIncident("hook_error", "warning")
	filled.IncConnectorIncident("hook_error", "error")
	filled.IncStuckSession("zzz")
	filled.ObserveWorkerTick("b", time.Second)
	filled.ObserveWorkerTick("a", time.Millisecond)
	filled.IncSSEStreams()
	testgolden.Assert(t, "metrics_exposition", map[string][]string{
		"filled": renderMasked(filled),
		"empty":  renderMasked(NewMetrics(nil)),
	})
}
