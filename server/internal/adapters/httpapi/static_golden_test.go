package httpapi

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"odea/server/internal/testgolden"
)

var staticGoldenFiles = []string{
	"index.html",
	"js/app.js",
	"js/mod.mjs",
	"vendor/agora-3d.vendor.js",
	"fonts/a.woff2",
	"passerelle/index.html",
	"pwa/icons/favicon-32.png",
	"pwa/manifest.webmanifest",
	"pwa/sw-removal.js",
	"pwa/sw.js",
}

var staticGoldenPaths = []string{
	"/", "/ui", "/ui/a/b", "/threads", "/threads/42", "/projects", "/documents", "/decks", "/network", "/usage",
	"/consumption", "/sessions", "/subscriptions", "/machines", "/people", "/logins", "/activity", "/settings",
	"/admin", "/admin-token", "/document", "/go", "/go/x", "/unknown", "/api/v3/threads",
	"/static/index.html", "/static/js/app.js", "/static/js/mod.mjs", "/static/vendor/agora-3d.js",
	"/static/vendor/agora-3d.vendor.js", "/static/fonts/a.woff2", "/static/icons/favicon-32.png",
	"/static/manifest.webmanifest", "/static/missing.js", "/favicon.ico", "/sw.js", "/api/v3/ui/sw.js",
	"/guest", "/guest/", "/guest/x", "/passerelle", "/passerelle/", "/gateway",
}

// probeStaticRoute describes what a request gets: matched pattern, status and headers.
func probeStaticRoute(rt *Router, method, target string) string {
	req := httptest.NewRequest(method, target, nil)
	_, pattern := rt.mux.Handler(req)
	rec := httptest.NewRecorder()
	rt.mux.ServeHTTP(rec, req)
	var headers []string
	for _, key := range slices.Sorted(maps.Keys(rec.Header())) {
		if key != "Last-Modified" {
			headers = append(headers, key+"="+strings.Join(rec.Header()[key], ","))
		}
	}
	return fmt.Sprintf("%s %s [%s] %d %s", method, target, pattern, rec.Code, strings.Join(headers, "; "))
}

func staticGoldenRouter(t *testing.T, without string) *Router {
	t.Helper()
	dir := t.TempDir()
	for _, name := range staticGoldenFiles {
		if without != "" && (name == without || strings.HasPrefix(name, without+"/")) {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("content of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rt := &Router{deps: Dependencies{StaticDir: dir}, mux: http.NewServeMux()}
	rt.registerStaticRoutes()
	return rt
}

func TestStaticRoutesGolden(t *testing.T) {
	t.Parallel()
	full := staticGoldenRouter(t, "")
	var all []string
	for _, path := range staticGoldenPaths {
		all = append(all, probeStaticRoute(full, http.MethodGet, path),
			probeStaticRoute(full, http.MethodHead, path), probeStaticRoute(full, http.MethodPost, path))
	}
	got := map[string][]string{"all files": all}
	// Each optional file or folder absent: only the lines that differ are kept.
	absent := append(slices.Clone(staticGoldenFiles), "pwa", "pwa/icons")
	for _, without := range absent {
		rt := staticGoldenRouter(t, without)
		diff := []string{}
		for _, path := range staticGoldenPaths {
			line := probeStaticRoute(rt, http.MethodGet, path)
			if !slices.Contains(all, line) {
				diff = append(diff, line)
			}
		}
		got["without "+without] = diff
	}
	for name, dir := range map[string]string{"empty dir setting": " ", "missing dir": filepath.Join(t.TempDir(), "none")} {
		rt := &Router{deps: Dependencies{StaticDir: dir}, mux: http.NewServeMux()}
		rt.registerStaticRoutes()
		got[name] = []string{probeStaticRoute(rt, http.MethodGet, "/"), probeStaticRoute(rt, http.MethodGet, "/static/index.html")}
	}
	testgolden.Assert(t, "static_routes", got)
}

func TestFormerScreenRedirectsGolden(t *testing.T) {
	t.Parallel()
	rt := staticGoldenRouter(t, "")
	var got []string
	for _, head := range slices.Sorted(maps.Keys(formerScreens)) {
		for _, rest := range []string{"", "/", "/42", "/42/fichiers", "/42/fichiers/9", "/a/b/c/d/e?q=1&r=2"} {
			got = append(got, probeStaticRoute(rt, http.MethodGet, "/"+head+rest))
		}
	}
	testgolden.Assert(t, "static_former_screens", got)
}
