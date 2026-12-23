package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/ports"
)

func TestRelaySSEStopsOnceTheSessionEnded(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rec := httptest.NewRecorder()
	beats := 0
	ended := func(context.Context) bool {
		beats++
		return beats == 3
	}

	RelaySSE(ctx, rec, http.NewResponseController(rec), make(chan ports.Event), time.Millisecond, ended)

	if ctx.Err() != nil || beats != 3 {
		t.Fatalf("beats = %d, context = %v; want the relay to return at the third beat", beats, ctx.Err())
	}
	if got := rec.Body.String(); got != ": ping\n\n: ping\n\n" {
		t.Fatalf("written = %q, want the two pings sent while the session was open", got)
	}
}
