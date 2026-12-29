package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func syntheticSecret(t *testing.T, seed byte) apiv3.SessionSecret {
	t.Helper()
	buf := make([]byte, apiv3.SessionSecretBytes)
	for i := range buf {
		buf[i] = seed + byte(i)
	}
	s, err := apiv3.GenerateSessionSecret(bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionSecretHeaderOnSessionCallsAndAbsentOnMachineCalls(t *testing.T) {
	sec := syntheticSecret(t, 11)
	var seen *http.Request
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = r
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		}, nil
	})

	c := New("https://odea.invalid", "tok")
	c.Http = &http.Client{Transport: rt}
	c.SessionSecret = sec

	if _, err := c.Raw("GET", "/api/v3/threads", nil, "62"); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get("X-Odea-Session") != "62" || seen.Header.Get(apiv3.SessionSecretHeader) != sec.Reveal() {
		t.Fatalf("Do session call headers = %v", seen.Header)
	}

	if _, err := c.Download("/api/v3/files/1", "62", 1024); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get("X-Odea-Session") != "62" || seen.Header.Get(apiv3.SessionSecretHeader) != sec.Reveal() {
		t.Fatalf("Download session call headers = %v", seen.Header)
	}

	if _, err := c.Deposit("/api/v3/files", "62", []byte("abc"), "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get("X-Odea-Session") != "62" || seen.Header.Get(apiv3.SessionSecretHeader) != sec.Reveal() {
		t.Fatalf("Deposit session call headers = %v", seen.Header)
	}

	if _, err := c.Raw("GET", "/api/v3/connector/config", nil, ""); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("machine Do sent secret header: %v", seen.Header)
	}

	if _, err := c.GetConditional("/api/v3/connector/catalog", ""); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("GetConditional sent secret header: %v", seen.Header)
	}

	if _, err := c.Download("/api/v3/connector/blob", "", 1024); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("machine Download sent secret header: %v", seen.Header)
	}

	if _, err := c.Deposit("/api/v3/connector/blob", "", []byte("abc"), "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("machine Deposit sent secret header: %v", seen.Header)
	}

	c.SessionSecret = ""
	if _, err := c.Raw("GET", "/api/v3/threads", nil, "62"); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("unprotected session sent secret header: %v", seen.Header)
	}
}

func TestSessionSecretNeverFollowsRedirectToOtherHost(t *testing.T) {
	sec := syntheticSecret(t, 29)
	cases := []struct {
		name     string
		location string
	}{
		{"other host", "https://other.invalid/steal"},
		{"https downgrade", "http://odea.invalid/downgrade"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, op := range []string{"do", "download", "deposit"} {
				t.Run(op, func(t *testing.T) {
					var hosts []string
					rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
						hosts = append(hosts, r.URL.Host)
						return &http.Response{
							StatusCode: http.StatusFound,
							Header:     http.Header{"Location": []string{tc.location}},
							Body:       io.NopCloser(strings.NewReader("")),
						}, nil
					})
					c := New("https://odea.invalid", "tok")
					c.Http = &http.Client{Transport: rt}
					c.SessionSecret = sec

					var err error
					switch op {
					case "do":
						_, err = c.Raw("GET", "/api/v3/threads", nil, "62")
					case "download":
						_, err = c.Download("/api/v3/files/1", "62", 1024)
					case "deposit":
						_, err = c.Deposit("/api/v3/files", "62", []byte("x"), "application/octet-stream")
					}
					if err == nil {
						t.Fatalf("%s: redirect to %s was followed", op, tc.location)
					}
					if len(hosts) != 1 || hosts[0] != "odea.invalid" {
						t.Fatalf("%s: contacted hosts %v, want only odea.invalid", op, hosts)
					}
					if strings.Contains(err.Error(), sec.Reveal()) {
						t.Fatalf("%s: error leaked secret: %v", op, err)
					}
				})
			}
		})
	}
}

func TestSessionSecretRedactedInClientFormatAndErrors(t *testing.T) {
	sec := syntheticSecret(t, 41)
	c := New("https://odea.invalid", "tok")
	c.SessionSecret = sec
	formatted := fmt.Sprintf("%v %+v %#v", c, c, c)
	if strings.Contains(formatted, sec.Reveal()) {
		t.Fatalf("client formatting leaked secret: %s", formatted)
	}
}
