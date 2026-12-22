package httpx

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// jsonBody is a 4 KiB JSON document, large enough for the compression middleware to gzip.
func jsonBody() []byte {
	return []byte(`{"text":"` + strings.Repeat("a", 4096) + `"}`)
}

// serveAndReadAccessLog runs one request through the same chain as the server (access log
// around compression) and returns the recorded response with the response_bytes of its line.
func serveAndReadAccessLog(t *testing.T, h http.Handler, req *http.Request) (*httptest.ResponseRecorder, int64) {
	t.Helper()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	chain := ObservabilityMiddleware(logger, nil, nil, nil)(CompressMiddleware(h))
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, req)

	line := logs.String()
	_, after, ok := strings.Cut(line, "msg=\"http request\"")
	if !ok {
		t.Fatalf("no access line written: %q", line)
	}
	_, value, ok := strings.Cut(after, "response_bytes=")
	if !ok {
		t.Fatalf("access line has no response_bytes: %q", line)
	}
	value, _, _ = strings.Cut(strings.TrimSpace(value), " ")
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		t.Fatalf("response_bytes %q is not a number: %v", value, err)
	}
	return rec, n
}

func TestAccessLogCountsCompressedBytes(t *testing.T) {
	t.Parallel()

	body := jsonBody()
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/threads/1", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec, got := serveAndReadAccessLog(t, h, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("response was not compressed: %v", rec.Header())
	}
	if got != int64(rec.Body.Len()) {
		t.Fatalf("response_bytes = %d, bytes on the wire = %d", got, rec.Body.Len())
	}
	if got >= int64(len(body)) {
		t.Fatalf("response_bytes = %d, want fewer than the %d plain bytes", got, len(body))
	}
}

func TestAccessLogCountsUncompressedBytes(t *testing.T) {
	t.Parallel()

	body := jsonBody()
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v3/threads/1", nil)

	rec, got := serveAndReadAccessLog(t, h, req)
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("response without Accept-Encoding was compressed: %v", rec.Header())
	}
	if got != int64(len(body)) || rec.Body.Len() != len(body) {
		t.Fatalf("response_bytes = %d, bytes on the wire = %d, want %d", got, rec.Body.Len(), len(body))
	}
}

func TestAccessLogCountsEventStreamBytes(t *testing.T) {
	t.Parallel()

	events := []string{"event: a\ndata: 1\n\n", "event: b\ndata: 22\n\n", "event: c\ndata: 333\n\n"}
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		rc := http.NewResponseController(w)
		for _, ev := range events {
			_, _ = io.WriteString(w, ev)
			_ = rc.Flush()
		}
	})
	// An event stream is never compressed, even for a client that accepts gzip.
	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	want := 0
	for _, ev := range events {
		want += len(ev)
	}
	rec, got := serveAndReadAccessLog(t, h, req)
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("event stream was compressed: %v", rec.Header())
	}
	if got != int64(want) || rec.Body.Len() != want {
		t.Fatalf("response_bytes = %d, bytes on the wire = %d, want %d", got, rec.Body.Len(), want)
	}
}

func TestAccessLogCountsEmptyResponse(t *testing.T) {
	t.Parallel()

	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/threads/1", nil)

	rec, got := serveAndReadAccessLog(t, h, req)
	if rec.Body.Len() != 0 || got != 0 {
		t.Fatalf("empty response: response_bytes = %d, bytes on the wire = %d, want 0", got, rec.Body.Len())
	}
}

func TestAccessLogCountsNoBytesForHead(t *testing.T) {
	t.Parallel()

	body := jsonBody()
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	// A HEAD response sends no body: the handler writes one, the log counts none.
	req := httptest.NewRequest(http.MethodHead, "/api/v3/threads/1", nil)

	_, got := serveAndReadAccessLog(t, h, req)
	if got != 0 {
		t.Fatalf("HEAD response_bytes = %d, want 0", got)
	}
}
