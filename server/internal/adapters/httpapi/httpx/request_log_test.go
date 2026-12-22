package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serveLogged runs one request through the access log at the given level.
func serveLogged(level slog.Level, path string, h http.HandlerFunc) string {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: level}))
	chain := RequestIDMiddleware(ObservabilityMiddleware(logger, nil, nil, nil)(h))
	chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	return logs.String()
}

// age makes the request look old enough to be slow, without sleeping.
func age(w http.ResponseWriter) {
	w.(*responseTracker).start = time.Now().Add(-2 * SlowRequestThreshold)
}

func requireOneLine(t *testing.T, logs string, wants ...string) {
	t.Helper()
	if strings.Count(logs, "\n") != 1 {
		t.Fatalf("want one line, got:\n%s", logs)
	}
	for _, want := range wants {
		if !strings.Contains(logs, want) {
			t.Fatalf("log line misses %q:\n%s", want, logs)
		}
	}
}

func answer(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
}

func TestRequestLogFastSuccessIsDebug(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusOK, http.StatusNotModified} {
		if logs := serveLogged(slog.LevelInfo, "/api/v3/threads", answer(status)); logs != "" {
			t.Fatalf("status %d wrote at info: %s", status, logs)
		}
		requireOneLine(t, serveLogged(slog.LevelDebug, "/api/v3/threads", answer(status)),
			"level=DEBUG", `msg="http request"`)
	}
}

func TestRequestLogSlowRequestIsOneWarnWithStages(t *testing.T) {
	t.Parallel()

	logs := serveLogged(slog.LevelInfo, "/api/v3/threads", func(w http.ResponseWriter, r *http.Request) {
		RecordRoutePattern(w, "GET /api/v3/threads")
		_, timer := NewStageTimer(r.Context())
		timer.Mark("first")
		timer.Mark("second")
		timer.stages[0].dur = 900 * time.Millisecond
		timer.stages[0].queries = 7
		timer.Describe("thread_id", 12)
		age(w)
	})
	requireOneLine(t, logs,
		"level=WARN", `msg="slow request"`, `route="GET /api/v3/threads"`, "request_id=", "duration_ms=",
		"thread_id=12", "db_round_trips=", "stage_first_ms=900", "stage_first_queries=7",
		"stage_second_queries=0", "slowest_stage=first")
}

func TestRequestLogSlowRequestWithoutTimer(t *testing.T) {
	t.Parallel()

	logs := serveLogged(slog.LevelInfo, "/api/v3/threads", func(w http.ResponseWriter, _ *http.Request) { age(w) })
	requireOneLine(t, logs, "level=WARN", `msg="slow request"`)
}

func TestRequestLogRefusalIsInfoWithItsCode(t *testing.T) {
	t.Parallel()

	logs := serveLogged(slog.LevelInfo, "/api/v3/threads", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusConflict, map[string]string{"error": "some_refusal"})
	})
	requireOneLine(t, logs, "level=INFO", "status=409", "error_code=some_refusal")
}

func TestRequestLogServerFailureIsError(t *testing.T) {
	t.Parallel()

	logs := serveLogged(slog.LevelInfo, "/api/v3/threads", answer(http.StatusInternalServerError))
	requireOneLine(t, logs, "level=ERROR", "status=500")

	logs = serveLogged(slog.LevelInfo, "/api/v3/threads", func(w http.ResponseWriter, r *http.Request) {
		_, timer := NewStageTimer(r.Context())
		timer.Mark("first")
		age(w)
		w.WriteHeader(http.StatusInternalServerError)
	})
	requireOneLine(t, logs, "level=ERROR", `msg="http request"`, "stage_first_ms=")
}

func TestRequestLogProbesAreSilent(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/healthz", "/metrics"} {
		logs := serveLogged(slog.LevelDebug, path, func(w http.ResponseWriter, _ *http.Request) { age(w) })
		if logs != "" {
			t.Fatalf("%s was logged: %s", path, logs)
		}
	}
}

func TestRequestLogWaitingRequestIsNotSlow(t *testing.T) {
	t.Parallel()

	h := func(w http.ResponseWriter, _ *http.Request) {
		age(w)
		// A recorder has no deadline to clear: only the waiting mark matters here.
		_ = DisableWriteDeadline(&unwrapOnly{w})
	}
	if logs := serveLogged(slog.LevelInfo, "/api/v3/ui/events", h); logs != "" {
		t.Fatalf("a waiting request was reported: %s", logs)
	}
}

// unwrapOnly stands for a writer wrapped over the tracker, as compression does.
type unwrapOnly struct{ http.ResponseWriter }

func (u *unwrapOnly) Unwrap() http.ResponseWriter { return u.ResponseWriter }
