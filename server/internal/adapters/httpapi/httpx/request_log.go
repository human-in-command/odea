package httpx

import (
	"log/slog"
	"net/http"
	"time"
)

// requestOutcome is what the request line reports once the handler has returned.
type requestOutcome struct {
	route         string
	status        int
	duration      time.Duration
	responseBytes int64
	refusalCode   string
	// waiting marks a long-poll or a stream: it lasts by design and is never slow.
	waiting bool
	timer   *StageTimer
}

// logRequest writes the one line of a request, probes excepted: error for a
// server failure, warn when slow, info for a refusal, debug otherwise. A server
// failure keeps the "http request" message even when slow: audits read it.
func logRequest(logger *slog.Logger, r *http.Request, o requestOutcome) {
	if logger == nil || r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
		return
	}
	slow := !o.waiting && o.duration >= SlowRequestThreshold
	level, msg := slog.LevelDebug, "http request"
	if o.status >= http.StatusBadRequest {
		level = slog.LevelInfo
	}
	if slow {
		level, msg = slog.LevelWarn, "slow request"
	}
	if o.status >= http.StatusInternalServerError {
		level, msg = slog.LevelError, "http request"
	}
	if !logger.Enabled(r.Context(), level) {
		return
	}
	attrs := []any{
		slog.String("request_id", RequestIDFromContext(r.Context())),
		slog.String("method", r.Method),
		slog.String("route", o.route),
		slog.String("path", r.URL.Path),
		slog.Int("status", o.status),
		slog.Float64("duration_ms", float64(o.duration.Microseconds())/1000.0),
		slog.Int64("response_bytes", o.responseBytes),
	}
	if o.refusalCode != "" {
		attrs = append(attrs, slog.String("error_code", o.refusalCode))
	}
	if actor, ok := ActorFromContext(r.Context()); ok && actor.IsAuthenticated() {
		attrs = append(attrs, slog.String("actor_kind", string(actor.Kind)))
	}
	if slow {
		attrs = append(attrs, o.timer.logAttrs()...)
	}
	logger.Log(r.Context(), level, msg, attrs...)
}
