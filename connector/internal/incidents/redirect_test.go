package incidents

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	odeaHost      = "odea.example.test"
	elsewhereHost = "elsewhere.example.test"
)

type fakeOdea struct {
	prefix   string
	location string

	accepted  int32
	elsewhere int32
}

func (f *fakeOdea) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host == elsewhereHost {
		atomic.AddInt32(&f.elsewhere, 1)
		return reply(req, http.StatusCreated, ""), nil
	}
	if f.prefix != "" && strings.HasPrefix(req.URL.Path, f.prefix) {
		return reply(req, http.StatusTemporaryRedirect, f.location), nil
	}
	atomic.AddInt32(&f.accepted, 1)
	return reply(req, http.StatusCreated, ""), nil
}

func reply(req *http.Request, status int, location string) *http.Response {
	h := make(http.Header)
	if location != "" {
		h.Set("Location", location)
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     h,
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}
}

func fakeReporter(t *testing.T, fallback bool, rt http.RoundTripper, url string) *Reporter {
	t.Helper()
	r := New(url, func() string { return "agora2-token" }, "box-1")
	if fallback {
		r.HTTP = nil
		old := guardedClient.Transport
		guardedClient.Transport = rt
		t.Cleanup(func() { guardedClient.Transport = old })
	} else {
		r.HTTP.Transport = rt
	}
	return r
}

func TestReporterRefusesRedirectToAnotherHost(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprintf("fallback=%t", fallback), func(t *testing.T) {
			rt := &fakeOdea{prefix: "/api/", location: "https://" + elsewhereHost + "/api/v3/connector/incidents"}
			r := fakeReporter(t, fallback, rt, "https://"+odeaHost)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := r.ReportSync(ctx, Incident{Kind: KindOther, Message: "redirect check"}); err == nil {
				t.Fatal("redirect to another host followed, want refused")
			}
			if n := atomic.LoadInt32(&rt.elsewhere); n != 0 {
				t.Fatalf("other host received %d request(s), want 0", n)
			}
		})
	}
}

func TestReporterFollowsRedirectOnSameHost(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprintf("fallback=%t", fallback), func(t *testing.T) {
			rt := &fakeOdea{prefix: "/old/", location: "/api/v3/connector/incidents"}
			r := fakeReporter(t, fallback, rt, "https://"+odeaHost+"/old")
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := r.ReportSync(ctx, Incident{Kind: KindOther, Message: "redirect check"}); err != nil {
				t.Fatalf("same-host redirect refused: %v", err)
			}
			if n := atomic.LoadInt32(&rt.accepted); n != 1 {
				t.Fatalf("same-host target accepted %d request(s), want 1", n)
			}
		})
	}
}
