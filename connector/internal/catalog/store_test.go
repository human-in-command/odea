package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/shared/apiv3"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonHTTPResponse(status int, etag string, v any) (*http.Response, error) {
	var buf bytes.Buffer
	if v != nil {
		if err := json.NewEncoder(&buf).Encode(v); err != nil {
			return nil, err
		}
	}
	h := http.Header{"Content-Type": []string{"application/json"}}
	if etag != "" {
		h.Set("ETag", etag)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(&buf),
	}, nil
}

func TestStoreLifecycle200_304_404_OfflineAndDisk0600(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "state", "catalog.json")

	var mode atomic.Int32 // 0: 200 v1, 1: 304, 2: 404, 3: offline error
	var seenIfNoneMatch []string

	cl := api.New("http://odea.invalid", "tok-secret")
	cl.Http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != Path {
			return jsonHTTPResponse(http.StatusNotFound, "", map[string]string{"error": "not_found"})
		}
		seenIfNoneMatch = append(seenIfNoneMatch, r.Header.Get("If-None-Match"))
		switch mode.Load() {
		case 0:
			return jsonHTTPResponse(http.StatusOK, `"cat-v1"`, sampleCatalogResponse())
		case 1:
			if r.Header.Get("If-None-Match") == `"cat-v1"` {
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     http.Header{"ETag": []string{`"cat-v1"`}},
					Body:       http.NoBody,
				}, nil
			}
			return jsonHTTPResponse(http.StatusInternalServerError, "", map[string]string{"error": "unexpected"})
		case 2:
			return jsonHTTPResponse(http.StatusNotFound, "", map[string]string{"error": "not_found", "why": "legacy"})
		default:
			return nil, errors.New("connection refused")
		}
	})}

	now := time.Unix(1_700_000_000, 0)
	store := NewStore(cachePath, nil)
	store.now = func() time.Time { return now }

	fetch := func(etag string) (api.ConditionalResponse, error) {
		return cl.GetConditional(Path, etag)
	}

	// Initial 200 OK populates memory and persists 0600 cache on disk.
	updated, err := store.Refresh(fetch)
	if err != nil || !updated {
		t.Fatalf("initial refresh: updated=%v err=%v", updated, err)
	}
	if store.ETag() != `"cat-v1"` || store.ContextWindow("claude-opus-5-5") != 1_000_000 {
		t.Fatalf("unexpected store state: etag=%q win=%d", store.ETag(), store.ContextWindow("claude-opus-5-5"))
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(cachePath)
		if err != nil {
			t.Fatalf("stat cache: %v", err)
		}
		if perm := st.Mode().Perm(); perm != 0o600 {
			t.Fatalf("cache file mode = %04o, want 0600", perm)
		}
	}

	// Subsequent 304 Not Modified sends If-None-Match and retains snapshot.
	mode.Store(1)
	updated, err = store.Refresh(fetch)
	if err != nil || updated {
		t.Fatalf("304 refresh: updated=%v err=%v", updated, err)
	}
	if len(seenIfNoneMatch) != 2 || seenIfNoneMatch[1] != `"cat-v1"` {
		t.Fatalf("If-None-Match headers = %v", seenIfNoneMatch)
	}
	if store.ContextWindow("claude-opus-5-5") != 1_000_000 {
		t.Fatal("304 wiped cached snapshot")
	}

	// NeedsRefresh respects 1h cadence after success.
	if store.NeedsRefresh() {
		t.Fatal("should not refresh immediately after 304")
	}
	now = now.Add(DefaultRefreshInterval)
	if !store.NeedsRefresh() {
		t.Fatal("expected NeedsRefresh=true after DefaultRefreshInterval")
	}

	// 404 (legacy server) keeps cached snapshot and sets retry backoff.
	mode.Store(2)
	updated, err = store.Refresh(fetch)
	var ref *api.Refusal
	if updated || !errors.As(err, &ref) || ref.Code != 404 {
		t.Fatalf("404 refresh: updated=%v err=%v", updated, err)
	}
	if store.ContextWindow("claude-opus-5-5") != 1_000_000 {
		t.Fatal("404 wiped cached snapshot")
	}
	if store.NeedsRefresh() {
		t.Fatal("expected retry backoff right after 404")
	}
	now = now.Add(DefaultRetryInterval)
	if !store.NeedsRefresh() {
		t.Fatal("expected NeedsRefresh=true after DefaultRetryInterval")
	}

	// Reloading from disk into a fresh Store restores snapshot & ETag offline.
	reloaded := NewStore(cachePath, nil)
	if reloaded.ETag() != `"cat-v1"` || reloaded.ContextWindow("claude-opus-5-5") != 1_000_000 {
		t.Fatalf("reloaded store = etag:%q win:%d", reloaded.ETag(), reloaded.ContextWindow("claude-opus-5-5"))
	}

	// Offline / unreachable server preserves reloaded snapshot safely.
	mode.Store(3)
	if _, err := reloaded.Refresh(fetch); err == nil {
		t.Fatal("expected error against offline transport")
	}
	if reloaded.ContextWindow("claude-opus-5-5") != 1_000_000 {
		t.Fatal("offline refresh wiped disk-loaded snapshot")
	}
}

func TestStoreIgnoresCorruptAndMissingDiskCache(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.json")
	sMissing := NewStore(missingPath, nil)
	if sMissing.Snapshot() != nil || sMissing.ContextWindow("claude-opus-5-5") != 0 {
		t.Fatalf("expected nil snapshot for missing file, got %+v", sMissing.Snapshot())
	}

	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged []string
	sCorrupt := NewStore(corruptPath, func(m string) { logged = append(logged, m) })
	if sCorrupt.Snapshot() != nil || len(logged) == 0 {
		t.Fatalf("expected corrupt cache ignored with log: snap=%v logged=%v", sCorrupt.Snapshot(), logged)
	}

	// 404 before any fetch leaves Store safely empty without panics.
	cl := api.New("http://odea.invalid", "tok")
	cl.Http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonHTTPResponse(http.StatusNotFound, "", map[string]string{"error": "not_found"})
	})}
	_, err := sMissing.Refresh(func(etag string) (api.ConditionalResponse, error) {
		return cl.GetConditional(Path, etag)
	})
	if err == nil || sMissing.Snapshot() != nil || sMissing.IsRetired("gemini", "gemini-4-argon") || sMissing.FallbackModels("gemini") != nil {
		t.Fatalf("unexpected pre-fetch 404 state: err=%v snap=%v", err, sMissing.Snapshot())
	}
}

func TestStoreRefresh200ReplacesPreviousSnapshot(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "catalog.json")
	v := 1
	cl := api.New("http://odea.invalid", "tok")
	cl.Http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp := sampleCatalogResponse()
		etag := `"cat-v1"`
		if v == 2 {
			resp.Version = "cat-v2"
			resp.Models["claude-opus-5-5"] = apiv3.CatalogModel{
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 2_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			}
			etag = `"cat-v2"`
		}
		return jsonHTTPResponse(http.StatusOK, etag, resp)
	})}

	store := NewStore(cachePath, nil)
	if updated, err := store.Refresh(func(etag string) (api.ConditionalResponse, error) {
		return cl.GetConditional(Path, etag)
	}); err != nil || !updated {
		t.Fatalf("v1 refresh: updated=%v err=%v", updated, err)
	}
	v = 2
	if updated, err := store.Refresh(func(etag string) (api.ConditionalResponse, error) {
		return cl.GetConditional(Path, etag)
	}); err != nil || !updated {
		t.Fatalf("v2 refresh: updated=%v err=%v", updated, err)
	}
	if store.ETag() != `"cat-v2"` || store.ContextWindow("claude-opus-5-5") != 2_000_000 {
		t.Fatalf("v2 not applied: etag=%q win=%d", store.ETag(), store.ContextWindow("claude-opus-5-5"))
	}
}

func TestStoreRefreshEmpty200KeepsPreviousSnapshotAndDiskCache(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "catalog.json")
	body := `{"version":"cat-v1"}`
	cl := api.New("http://odea.invalid", "tok")
	cl.Http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		if body != "" {
			return jsonHTTPResponse(http.StatusOK, `"cat-v1"`, sampleCatalogResponse())
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Etag": {`"empty"`}}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	fetch := func(etag string) (api.ConditionalResponse, error) { return cl.GetConditional(Path, etag) }
	var logged []string
	store := NewStore(cachePath, func(m string) { logged = append(logged, m) })
	if updated, err := store.Refresh(fetch); err != nil || !updated {
		t.Fatalf("good refresh: updated=%v err=%v", updated, err)
	}
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	win := store.ContextWindow("claude-opus-5-5")
	body = ""
	if updated, err := store.Refresh(fetch); err == nil || updated {
		t.Fatalf("empty 200 must be refused: updated=%v err=%v", updated, err)
	}
	after, _ := os.ReadFile(cachePath)
	if !bytes.Equal(before, after) || store.ETag() != `"cat-v1"` || store.ContextWindow("claude-opus-5-5") != win || len(logged) == 0 {
		t.Fatalf("previous state not kept: etag=%q logged=%v", store.ETag(), logged)
	}
}
