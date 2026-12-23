package incidents

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A redirect to another host is refused: the other server gets no request.
func TestReporterRefusesRedirectToAnotherHost(t *testing.T) {
	var otherHits int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		atomic.AddInt32(&otherHits, 1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer other.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, other.URL+"/api/v3/connector/incidents", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	cases := map[string]func(r *Reporter){
		"reporter from New":         func(*Reporter) {},
		"fallback without a client": func(r *Reporter) { r.HTTP = nil },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			atomic.StoreInt32(&otherHits, 0)
			r := New(origin.URL, func() string { return "agora2-token" }, "box-1")
			setup(r)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := r.ReportSync(ctx, Incident{Kind: KindOther, Message: "redirect check"}); err == nil {
				t.Fatal("redirect to another host followed, want refused")
			}
			if n := atomic.LoadInt32(&otherHits); n != 0 {
				t.Fatalf("other host received %d request(s), want 0", n)
			}
		})
	}
}

// A redirect that stays on the same host is still followed.
func TestReporterFollowsRedirectOnSameHost(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/old/") {
			http.Redirect(w, req, "/api/v3/connector/incidents", http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer origin.Close()

	r := New(origin.URL+"/old", func() string { return "agora2-token" }, "box-1")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.ReportSync(ctx, Incident{Kind: KindOther, Message: "redirect check"}); err != nil {
		t.Fatalf("same-host redirect refused: %v", err)
	}
}
