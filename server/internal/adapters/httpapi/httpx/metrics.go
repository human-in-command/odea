package httpx

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// DBPoolStats holds a point-in-time snapshot of database connection pool usage.
type DBPoolStats struct {
	AcquiredConns int32
	IdleConns     int32
	TotalConns    int32
}

// defaultDurationBuckets defines Prometheus histogram latency upper bounds in seconds.
var defaultDurationBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

type reqMetricKey struct {
	method      string
	route       string
	statusClass string
}

type histogramKey struct {
	routeFamily string
	statusClass string
}

type incidentMetricKey struct {
	kind     string
	severity string
}

type durationHistogram struct {
	buckets []uint64
	count   uint64
	sum     float64
}

// observe adds one duration, in seconds, to the histogram.
func (h *durationHistogram) observe(secs float64) {
	for i, bound := range defaultDurationBuckets {
		if secs <= bound {
			h.buckets[i]++
		}
	}
	h.count++
	h.sum += secs
}

func newDurationHistogram() *durationHistogram {
	return &durationHistogram{buckets: make([]uint64, len(defaultDurationBuckets))}
}

// Metrics collects lightweight Prometheus / OpenMetrics counters, histograms,
// and gauges without external dependencies.
type Metrics struct {
	mu                 sync.Mutex
	version            string
	commit             string
	requests           map[reqMetricKey]uint64
	durations          map[histogramKey]*durationHistogram
	uiJSErrors         map[string]uint64
	connectorIncidents map[incidentMetricKey]uint64
	stuckSessions      map[string]uint64
	// secretRefusals counts the calls refused for a protected session.
	secretRefusals   map[apiv3.RefusalCode]uint64
	workerTicks      map[string]*durationHistogram
	SseActiveStreams atomic.Int64
	poolStatsFn      func() DBPoolStats
}

// NewMetrics creates a new Metrics registry. poolStatsFn is optional.
func NewMetrics(poolStatsFn func() DBPoolStats) *Metrics {
	return &Metrics{
		version:            "dev",
		commit:             "dev",
		requests:           make(map[reqMetricKey]uint64),
		durations:          make(map[histogramKey]*durationHistogram),
		uiJSErrors:         make(map[string]uint64),
		connectorIncidents: make(map[incidentMetricKey]uint64),
		stuckSessions:      make(map[string]uint64),
		secretRefusals:     make(map[apiv3.RefusalCode]uint64),
		workerTicks:        make(map[string]*durationHistogram),
		poolStatsFn:        poolStatsFn,
	}
}

// SetBuildInfo sets the version and commit exposed via odea_build_info.
func (m *Metrics) SetBuildInfo(version, commit string) {
	if m == nil {
		return
	}
	v := strings.TrimSpace(version)
	if v == "" {
		v = "dev"
	}
	c := strings.TrimSpace(commit)
	if c == "" {
		c = "dev"
	}
	m.mu.Lock()
	m.version = v
	m.commit = c
	m.mu.Unlock()
}

// IncSSEStreams increments the active SSE stream gauge.
func (m *Metrics) IncSSEStreams() {
	if m == nil {
		return
	}
	m.SseActiveStreams.Add(1)
}

// DecSSEStreams decrements the active SSE stream gauge.
func (m *Metrics) DecSSEStreams() {
	if m == nil {
		return
	}
	m.SseActiveStreams.Add(-1)
}

// ActiveSSEStreams returns the current number of open SSE streams.
func (m *Metrics) ActiveSSEStreams() int64 {
	if m == nil {
		return 0
	}
	return m.SseActiveStreams.Load()
}

// IncUIJSError increments the bounded client JS error counter by error kind.
func (m *Metrics) IncUIJSError(kind string) {
	if m == nil {
		return
	}
	normalized := normalizeJSErrorKind(kind)
	m.mu.Lock()
	m.uiJSErrors[normalized]++
	m.mu.Unlock()
}

func normalizeJSErrorKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case "js_error":
		return "js_error"
	case "js_unhandled_rejection":
		return "js_unhandled_rejection"
	default:
		return "other"
	}
}

// IncConnectorIncident increments the bounded connector incident counter by kind and severity.
func (m *Metrics) IncConnectorIncident(kind, severity string) {
	if m == nil {
		return
	}
	key := incidentMetricKey{
		kind:     domain.NormalizeIncidentKind(kind),
		severity: domain.NormalizeIncidentSeverity(severity),
	}
	m.mu.Lock()
	m.connectorIncidents[key]++
	m.mu.Unlock()
}

// IncStuckSession increments the bounded stuck-session counter by trigger reason.
func (m *Metrics) IncStuckSession(reason string) {
	if m == nil {
		return
	}
	norm := domain.NormalizeStuckReason(reason)
	m.mu.Lock()
	m.stuckSessions[norm]++
	m.mu.Unlock()
}

// RouteFamily maps an HTTP request path to a strictly bounded Prometheus label
// value so dynamic IDs never cause label cardinality explosion.
func RouteFamily(path string) string {
	p := strings.TrimSpace(path)
	if idx := strings.IndexByte(p, '?'); idx >= 0 {
		p = p[:idx]
	}
	// Strip optional Go ServeMux method prefix (e.g., "GET /api/v3/threads/{id}").
	if sp := strings.IndexByte(p, ' '); sp >= 0 {
		p = strings.TrimSpace(p[sp+1:])
	}
	switch {
	case p == "/healthz" || p == "/readyz" || p == "/metrics" || p == "/api/v3/health":
		return "health"
	case p == "/api/v3/ui/events":
		return "events"
	case p == "/api/v3/connector" || strings.HasPrefix(p, "/api/v3/connector/"):
		return "connector"
	case p == "/api/v3/gateway" || strings.HasPrefix(p, "/api/v3/gateway/") ||
		p == "/gateway" || strings.HasPrefix(p, "/gateway/") ||
		p == "/passerelle" || strings.HasPrefix(p, "/passerelle/") ||
		p == "/guest" || strings.HasPrefix(p, "/guest/"):
		return "gateway"
	case strings.Contains(p, "/attachments"):
		return "attachments"
	case strings.Contains(p, "/decks"):
		return "decks"
	case strings.Contains(p, "/documents") || strings.Contains(p, "/sheets"):
		return "documents"
	case strings.HasPrefix(p, "/api/v3/threads") || strings.HasPrefix(p, "/api/v3/ui/threads"):
		return "threads"
	case p == "/" || p == "/sw.js" || p == "/favicon.ico" ||
		strings.HasPrefix(p, "/static/") || strings.HasPrefix(p, "/api/v3/ui/"):
		return "ui"
	default:
		return "other"
	}
}

func statusClassLabel(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 300 && status < 400:
		return "3xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500 && status < 600:
		return "5xx"
	default:
		return "other"
	}
}

// Observe records one completed HTTP request.
func (m *Metrics) Observe(method, route, path string, status int, d time.Duration) {
	if m == nil {
		return
	}
	if route == "" {
		route = "unmatched"
	}
	class := statusClassLabel(status)
	familySource := path
	if familySource == "" {
		familySource = route
	}
	family := RouteFamily(familySource)
	secs := d.Seconds()
	if secs < 0 {
		secs = 0
	}

	m.mu.Lock()
	m.requests[reqMetricKey{method: method, route: route, statusClass: class}]++

	hk := histogramKey{routeFamily: family, statusClass: class}
	h, ok := m.durations[hk]
	if !ok {
		h = newDurationHistogram()
		m.durations[hk] = h
	}
	h.observe(secs)
	m.mu.Unlock()
}

// ObserveWorkerTick records the duration of one tick of a worker loop. The loop name is
// the only label: the set of loops is fixed in code.
func (m *Metrics) ObserveWorkerTick(loop string, d time.Duration) {
	if m == nil {
		return
	}
	secs := max(d.Seconds(), 0)
	m.mu.Lock()
	h, ok := m.workerTicks[loop]
	if !ok {
		h = newDurationHistogram()
		m.workerTicks[loop] = h
	}
	h.observe(secs)
	m.mu.Unlock()
}

// ServeHTTP renders collected metrics in Prometheus text exposition format.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	var b strings.Builder
	m.writeRegistry(&b)
	m.writeSSEStreams(&b)
	writeRuntimeStats(&b)
	m.writePoolStats(&b)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	// Best-effort write on the HTTP response stream.
	_, _ = w.Write([]byte(b.String()))
}

// writeRegistry renders every family guarded by m.mu, as one snapshot.
func (m *Metrics) writeRegistry(b *strings.Builder) {
	m.mu.Lock()
	defer m.mu.Unlock()
	writeBuildInfo(b, m.version, m.commit)
	writeRequestCounters(b, m.requests)
	writeRequestDurations(b, m.durations)
	writeUIJSErrors(b, m.uiJSErrors)
	writeConnectorIncidents(b, m.connectorIncidents)
	writeStuckSessions(b, m.stuckSessions)
	writeSessionSecretRefusals(b, m.secretRefusals)
	writeWorkerTickHistogram(b, m.workerTicks)
}

func writeBuildInfo(b *strings.Builder, version, commit string) {
	b.WriteString("# HELP odea_build_info Build and runtime identity of the Odea server.\n")
	b.WriteString("# TYPE odea_build_info gauge\n")
	fmt.Fprintf(b, "odea_build_info{version=%q,commit=%q,go_version=%q} 1\n", version, commit, runtime.Version())
}

// writeRequestCounters renders the request counter, ordered by route, method and status.
func writeRequestCounters(b *strings.Builder, requests map[reqMetricKey]uint64) {
	keys := slices.SortedFunc(maps.Keys(requests), func(a, c reqMetricKey) int {
		return cmp.Or(cmp.Compare(a.route, c.route), cmp.Compare(a.method, c.method), cmp.Compare(a.statusClass, c.statusClass))
	})
	b.WriteString("# HELP odea_http_requests_total Total number of HTTP requests handled.\n")
	b.WriteString("# TYPE odea_http_requests_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(b, "odea_http_requests_total{method=%q,route=%q,status_class=%q} %d\n",
			k.method, k.route, k.statusClass, requests[k])
	}
}

func writeRequestDurations(b *strings.Builder, durations map[histogramKey]*durationHistogram) {
	keys := slices.SortedFunc(maps.Keys(durations), func(a, c histogramKey) int {
		return cmp.Or(cmp.Compare(a.routeFamily, c.routeFamily), cmp.Compare(a.statusClass, c.statusClass))
	})
	b.WriteString("# HELP odea_http_request_duration_seconds HTTP request latency histogram.\n")
	b.WriteString("# TYPE odea_http_request_duration_seconds histogram\n")
	for _, k := range keys {
		labels := fmt.Sprintf("route_family=%q,status_class=%q", k.routeFamily, k.statusClass)
		writeHistogramSeries(b, "odea_http_request_duration_seconds", labels, durations[k])
	}
}

// writeHistogramSeries renders the buckets, sum and count of one labelled histogram.
func writeHistogramSeries(b *strings.Builder, name, labels string, h *durationHistogram) {
	for i, bound := range defaultDurationBuckets {
		le := strconv.FormatFloat(bound, 'f', -1, 64)
		fmt.Fprintf(b, "%s_bucket{%s,le=%q} %d\n", name, labels, le, h.buckets[i])
	}
	fmt.Fprintf(b, "%s_bucket{%s,le=\"+Inf\"} %d\n", name, labels, h.count)
	fmt.Fprintf(b, "%s_sum{%s} %.6f\n", name, labels, h.sum)
	fmt.Fprintf(b, "%s_count{%s} %d\n", name, labels, h.count)
}

func writeUIJSErrors(b *strings.Builder, errorsByKind map[string]uint64) {
	b.WriteString("# HELP odea_ui_js_errors_total Total number of client-side JavaScript errors reported via UI telemetry.\n")
	b.WriteString("# TYPE odea_ui_js_errors_total counter\n")
	for _, k := range slices.Sorted(maps.Keys(errorsByKind)) {
		fmt.Fprintf(b, "odea_ui_js_errors_total{kind=%q} %d\n", k, errorsByKind[k])
	}
}

func writeConnectorIncidents(b *strings.Builder, incidents map[incidentMetricKey]uint64) {
	keys := slices.SortedFunc(maps.Keys(incidents), func(a, c incidentMetricKey) int {
		return cmp.Or(cmp.Compare(a.kind, c.kind), cmp.Compare(a.severity, c.severity))
	})
	b.WriteString("# HELP odea_connector_incidents_total Total number of connector and hook incidents recorded.\n")
	b.WriteString("# TYPE odea_connector_incidents_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(b, "odea_connector_incidents_total{kind=%q,severity=%q} %d\n",
			k.kind, k.severity, incidents[k])
	}
}

func writeStuckSessions(b *strings.Builder, stuck map[string]uint64) {
	b.WriteString("# HELP odea_stuck_sessions_total Total number of stuck agent sessions detected.\n")
	b.WriteString("# TYPE odea_stuck_sessions_total counter\n")
	for _, k := range slices.Sorted(maps.Keys(stuck)) {
		fmt.Fprintf(b, "odea_stuck_sessions_total{reason=%q} %d\n", k, stuck[k])
	}
}

func (m *Metrics) writeSSEStreams(b *strings.Builder) {
	b.WriteString("# HELP odea_sse_active_streams Number of currently open SSE event streams.\n")
	b.WriteString("# TYPE odea_sse_active_streams gauge\n")
	fmt.Fprintf(b, "odea_sse_active_streams %d\n", m.SseActiveStreams.Load())
}

// writeRuntimeStats renders the Go runtime figures.
func writeRuntimeStats(b *strings.Builder) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	b.WriteString("# HELP go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(b, "go_goroutines %d\n", runtime.NumGoroutine())
	b.WriteString("# HELP go_memstats_alloc_bytes Number of bytes allocated and still in use.\n")
	b.WriteString("# TYPE go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(b, "go_memstats_alloc_bytes %d\n", ms.Alloc)
	b.WriteString("# HELP go_memstats_heap_inuse_bytes Number of heap bytes that are in use.\n")
	b.WriteString("# TYPE go_memstats_heap_inuse_bytes gauge\n")
	fmt.Fprintf(b, "go_memstats_heap_inuse_bytes %d\n", ms.HeapInuse)
	b.WriteString("# HELP go_memstats_sys_bytes Number of bytes obtained from system.\n")
	b.WriteString("# TYPE go_memstats_sys_bytes gauge\n")
	fmt.Fprintf(b, "go_memstats_sys_bytes %d\n", ms.Sys)
	b.WriteString("# HELP go_gc_completed_cycles_total Total number of completed GC cycles.\n")
	b.WriteString("# TYPE go_gc_completed_cycles_total counter\n")
	fmt.Fprintf(b, "go_gc_completed_cycles_total %d\n", ms.NumGC)
}

// writePoolStats renders the PostgreSQL pool gauges when the server reports a pool.
func (m *Metrics) writePoolStats(b *strings.Builder) {
	if m.poolStatsFn == nil {
		return
	}
	st := m.poolStatsFn()
	b.WriteString("# HELP odea_db_pool_acquired_conns Currently acquired PostgreSQL connections.\n")
	b.WriteString("# TYPE odea_db_pool_acquired_conns gauge\n")
	fmt.Fprintf(b, "odea_db_pool_acquired_conns %d\n", st.AcquiredConns)
	b.WriteString("# HELP odea_db_pool_idle_conns Currently idle PostgreSQL connections.\n")
	b.WriteString("# TYPE odea_db_pool_idle_conns gauge\n")
	fmt.Fprintf(b, "odea_db_pool_idle_conns %d\n", st.IdleConns)
	b.WriteString("# HELP odea_db_pool_total_conns Total PostgreSQL connections in pool.\n")
	b.WriteString("# TYPE odea_db_pool_total_conns gauge\n")
	fmt.Fprintf(b, "odea_db_pool_total_conns %d\n", st.TotalConns)
}

// writeWorkerTickHistogram renders odea_worker_tick_duration_seconds, one series per loop.
// The caller holds m.mu. The family is always listed, even before the first tick.
func writeWorkerTickHistogram(b *strings.Builder, ticks map[string]*durationHistogram) {
	b.WriteString("# HELP odea_worker_tick_duration_seconds Duration of one worker loop tick, by loop.\n")
	b.WriteString("# TYPE odea_worker_tick_duration_seconds histogram\n")
	for _, loop := range slices.Sorted(maps.Keys(ticks)) {
		writeHistogramSeries(b, "odea_worker_tick_duration_seconds", fmt.Sprintf("loop=%q", loop), ticks[loop])
	}
}
