package connector

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func TestConnectorRefreshCatalogWiresToolsAndPersists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var hits atomic.Int32
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v3/connector/catalog" {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewBufferString(`{"error":"not_found"}`)),
			}, nil
		}
		n := hits.Add(1)
		if n == 2 && r.Header.Get("If-None-Match") == `"cat-conn-1"` {
			return &http.Response{
				StatusCode: http.StatusNotModified,
				Header:     http.Header{"ETag": []string{`"cat-conn-1"`}},
				Body:       http.NoBody,
			}, nil
		}
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(apiv3.ModelCatalogResponse{
			Version: "cat-conn-1",
			WindowSuffixes: map[string]apiv3.CatalogContextWindow{
				"[1m]": {Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			Tools: map[string]apiv3.CatalogTool{
				"gemini": {
					DisplayName:    "Gemini",
					FallbackModels: []string{"gemini-4-neon-medium"},
					DefaultModel:   "gemini-4-neon-medium",
				},
			},
			Models: map[string]apiv3.CatalogModel{
				"gemini-4-neon": {
					ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
				},
				"gemini-4-argon": {
					RetiredInTools: []string{"gemini"},
					ContextWindow:  &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
				},
			},
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}, "ETag": []string{`"cat-conn-1"`}},
			Body:       io.NopCloser(&buf),
		}, nil
	}))

	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok-test", machine.LocalePath(), nil)

	changed, err := c.RefreshCatalog()
	if err != nil || !changed {
		t.Fatalf("first RefreshCatalog: changed=%v err=%v", changed, err)
	}
	if !c.Catalog.IsRetired("gemini", "gemini-4-argon-high") {
		t.Fatal("expected wired Catalog to report retired gemini-4-argon-high")
	}
	if got := c.Catalog.ContextWindow("custom[1m]"); got != 1_000_000 {
		t.Fatalf("window suffix [1m] = %d, want 1000000", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".odea", "state", "catalog.json")); err != nil {
		t.Fatalf("expected catalog.json in temp state dir: %v", err)
	}

	// Second call sends If-None-Match and receives 304.
	changed, err = c.RefreshCatalog()
	if err != nil || changed {
		t.Fatalf("304 RefreshCatalog: changed=%v err=%v", changed, err)
	}
}

func TestConnectorRefreshCatalog404LegacyServer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(`{"error":"not_found"}`)),
		}, nil
	}))

	var logs []string
	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok-test", machine.LocalePath(), func(m string) { logs = append(logs, m) })
	changed, err := c.RefreshCatalog()
	if err != nil || changed {
		t.Fatalf("404 must be handled safely: changed=%v err=%v", changed, err)
	}
	if len(logs) == 0 {
		t.Fatal("expected legacy server log line")
	}
}
