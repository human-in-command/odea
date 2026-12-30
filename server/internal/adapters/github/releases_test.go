package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answering(status int, body string, seen *http.Request) *Releases {
	return NewReleases(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if seen != nil {
			*seen = *r
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})})
}

const stableAnswer = `{"tag_name":"v1.4.0","html_url":"https://example.test/r/v1.4.0","published_at":"2027-03-01T10:00:00Z"}`

func TestLatestReleaseSendsAnOrdinaryRequest(t *testing.T) {
	var seen http.Request
	got, err := answering(http.StatusOK, stableAnswer, &seen).LatestRelease(context.Background())
	if err != nil || got.Version != "1.4.0" || got.NotesURL != "https://example.test/r/v1.4.0" {
		t.Fatalf("release %+v, %v", got, err)
	}
	if seen.Method != http.MethodGet || seen.URL.String() != LatestReleaseURL || seen.Body != nil {
		t.Fatalf("request %s %s", seen.Method, seen.URL)
	}
	if len(seen.Header) != 1 || seen.Header.Get("Accept") == "" {
		t.Fatalf("headers beyond Accept: %v", seen.Header)
	}
}

func TestLatestReleaseFailures(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"rate limited": {http.StatusForbidden, stableAnswer},
		"not json":     {http.StatusOK, "<html>"},
		"pre-release":  {http.StatusOK, strings.Replace(stableAnswer, "v1.4.0\"", "v1.4.0-rc.1\"", 1)},
		"draft":        {http.StatusOK, strings.Replace(stableAnswer, "{", `{"draft":true,`, 1)},
	} {
		if _, err := answering(c.status, c.body, nil).LatestRelease(context.Background()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
