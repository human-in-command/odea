package messaging

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostMessageRefusesNULInAPlainTextBody(t *testing.T) {
	h := &Handler{deps: Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	req := httptest.NewRequest(http.MethodPost, "/api/v3/threads/7/messages", strings.NewReader("hello\x00"))
	req.Header.Set("Content-Type", "text/plain")
	req.SetPathValue("thread_id", "7")
	rec := httptest.NewRecorder()

	h.handlePostMessage(rec, req)

	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "`content` holds a NUL character") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}
