package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/installation"
	"odea/connector/internal/state"
)

type enrollRoundTripFunc func(*http.Request) (*http.Response, error)

func (f enrollRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Enrolling a machine persists the Odea URL (and machine name) in
// ~/.odea/config.json alongside the pinned publication key, so
// `odea connector` works immediately after `odea enroll`.
func TestRunEnrollPersistsURLAndMachineInConfig(t *testing.T) {
	const (
		baseURL = "https://odea.example.com"
		pubKey  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	)
	prevTransport := api.Transport
	tr := &http.Transport{}
	tr.RegisterProtocol("https", enrollRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v3/enroll/installation" {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":"not_found"}`)),
			}, nil
		}
		body, _ := json.Marshal(map[string]any{
			"token":           "agora2-test-token-123",
			"machine":         "workstation",
			"publication_key": pubKey,
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(body)),
		}, nil
	}))
	api.Transport = tr
	t.Cleanup(func() { api.Transport = prevTransport })

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ODEA_URL", "")

	var out strings.Builder
	code := runEnroll([]string{"--url", baseURL + "/", "--code", "K7QM-2XPA", "--machine", "workstation"}, &out)
	if code != grammar.OK {
		t.Fatalf("runEnroll exit %d: %s", code, out.String())
	}

	paths, err := state.Here()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(paths.Config)
	if err != nil {
		t.Fatalf("reading %s: %v", paths.Config, err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parsing %s: %v (%s)", paths.Config, err, string(raw))
	}
	if cfg["url"] != baseURL {
		t.Errorf("config url = %v, want %q", cfg["url"], baseURL)
	}
	if cfg["machine"] != "workstation" {
		t.Errorf("config machine = %v, want %q", cfg["machine"], "workstation")
	}
	if cfg["publication_key"] != pubKey {
		t.Errorf("config publication_key = %v, want %q", cfg["publication_key"], pubKey)
	}
	if got := localURL("", paths); got != baseURL {
		t.Errorf("localURL after enroll = %q, want %q", got, baseURL)
	}
}

func TestLocalURLRejectsNonString(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		envURL  string
		want    string
	}{
		{"numeric url falls back to env", `{"url": 123}`, "https://env.example.com/", "https://env.example.com"},
		{"bool url falls back to default", `{"url": true}`, "", installation.DefaultURL},
		{"object url falls back to env", `{"url": {"href": "https://bad.example.com"}}`, "https://env.example.com", "https://env.example.com"},
		{"array url falls back to default", `{"url": ["https://bad.example.com"]}`, "", installation.DefaultURL},
		{"null url falls back to env", `{"url": null}`, "https://env.example.com", "https://env.example.com"},
		{"string url with trailing slash wins over env", `{"url": "https://cfg.example.com///"}`, "https://env.example.com", "https://cfg.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("ODEA_URL", tc.envURL)
			paths, err := state.Here()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(paths.Config), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(paths.Config, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := localURL("", paths); got != tc.want {
				t.Fatalf("localURL() = %q, want %q", got, tc.want)
			}
			if got := localURL("https://explicit.example.com/", paths); got != "https://explicit.example.com" {
				t.Fatalf("explicit localURL() = %q, want https://explicit.example.com", got)
			}
		})
	}
}
