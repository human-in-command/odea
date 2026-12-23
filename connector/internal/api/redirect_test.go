package api

import (
	"net/http"
	"net/url"
	"testing"
)

func redirectRequest(t *testing.T, raw string) *http.Request {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Request{URL: u}
}

func TestCheckRedirectRules(t *testing.T) {
	cases := []struct {
		name string
		from string
		to   string
		ok   bool
	}{
		{"same address is followed", "https://odea.example.test/api", "https://odea.example.test/api", true},
		{"other host is refused", "https://odea.example.test/api", "https://other.example.test/api", false},
		{"same host on another port is refused", "https://odea.example.test/api", "https://odea.example.test:8443/api", false},
		{"https to http is refused", "https://odea.example.test/api", "http://odea.example.test/api", false},
		{"http to https is followed", "http://odea.example.test/api", "https://odea.example.test/api", true},
		{"http to http is followed", "http://odea.example.test/api", "http://odea.example.test/other", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			via := []*http.Request{redirectRequest(t, tc.from)}
			err := CheckRedirect(redirectRequest(t, tc.to), via)
			if tc.ok && err != nil {
				t.Fatalf("redirect refused: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("redirect followed, want refused")
			}
		})
	}
}

func TestCheckRedirectRefusesDowngradeInChain(t *testing.T) {
	// http -> https -> http: the last hop downgrades https to http on the same host.
	via := []*http.Request{
		redirectRequest(t, "http://odea.example.test/start"),
		redirectRequest(t, "https://odea.example.test/middle"),
	}
	if err := CheckRedirect(redirectRequest(t, "http://odea.example.test/end"), via); err == nil {
		t.Fatal("downgrade from https to http followed, want refused")
	}
}

func TestCheckRedirectStopsAfterTenRedirects(t *testing.T) {
	chain := func(n int) []*http.Request {
		via := make([]*http.Request, n)
		for i := range via {
			via[i] = redirectRequest(t, "https://odea.example.test/loop")
		}
		return via
	}
	req := redirectRequest(t, "https://odea.example.test/loop")
	if err := CheckRedirect(req, chain(9)); err != nil {
		t.Fatalf("ninth redirect refused: %v", err)
	}
	if err := CheckRedirect(req, chain(10)); err == nil {
		t.Fatal("tenth redirect followed, want refused")
	}
}

func TestCheckRedirectWithoutPreviousRequest(t *testing.T) {
	if err := CheckRedirect(redirectRequest(t, "https://odea.example.test/api"), nil); err != nil {
		t.Fatalf("first request refused: %v", err)
	}
}
