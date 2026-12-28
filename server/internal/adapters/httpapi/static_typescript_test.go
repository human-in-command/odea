package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const typedSource = `import type { Shape } from './shapes.ts';
import { Unused } from './side.ts';
import { area, type Size } from './area.ts';

export class Box {
  declare label: string;
  width: number = 1;
}

export function describe(shape: Shape, size?: Size): string {
  return area(shape as Shape) + ' é';
}
`

func typeScriptRouter(t *testing.T, files map[string]string) (*Router, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "web")
	writeFixtures(t, dir, files)
	writeFixtures(t, root, map[string]string{"outside.ts": "export const secret: number = 1;\n"})
	router := &Router{deps: Dependencies{StaticDir: dir}, mux: http.NewServeMux()}
	router.registerStaticRoutes()
	return router, dir
}

func writeFixtures(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func get(router *Router, target string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response := httptest.NewRecorder()
	router.mux.ServeHTTP(response, request)
	return response
}

func TestTypeScriptModuleIsServedWithoutItsTypes(t *testing.T) {
	t.Parallel()
	router, _ := typeScriptRouter(t, map[string]string{"js/core/box.ts": typedSource, "guest/page.ts": typedSource})
	for _, target := range []string{"/static/js/core/box.ts", "/static/guest/page.ts"} {
		response := get(router, target)
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, response.Code)
		}
		for name, want := range map[string]string{
			"Content-Type":           "text/javascript; charset=utf-8",
			"Cache-Control":          "no-cache",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := response.Header().Get(name); got != want {
				t.Errorf("%s: %s = %q, want %q", target, name, got, want)
			}
		}
		if got := response.Header().Get("Last-Modified"); got != "" {
			t.Errorf("%s: Last-Modified = %q, only the ETag may revalidate", target, got)
		}
		body := response.Body.String()
		for _, want := range []string{`from "./side.ts"`, `from "./area.ts"`, "width = 1", " é",
			"//# sourceMappingURL=" + filepath.Base(target) + ".map\n"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: served code lacks %q:\n%s", target, want, body)
			}
		}
		for _, gone := range []string{"shapes.ts", "Shape", "Size", "string", "number", "label", " as "} {
			if strings.Contains(body, gone) {
				t.Errorf("%s: served code still holds %q:\n%s", target, gone, body)
			}
		}
	}
}

func TestTypeScriptSourceMapHoldsTheSource(t *testing.T) {
	t.Parallel()
	router, _ := typeScriptRouter(t, map[string]string{"js/box.ts": typedSource})
	response := get(router, "/static/js/box.ts.map")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("status %d, type %q", response.Code, response.Header().Get("Content-Type"))
	}
	var sourceMap struct {
		Version        int      `json:"version"`
		Sources        []string `json:"sources"`
		SourcesContent []string `json:"sourcesContent"`
		Mappings       string   `json:"mappings"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &sourceMap); err != nil {
		t.Fatal(err)
	}
	if sourceMap.Version != 3 || sourceMap.Mappings == "" || !slices.Equal(sourceMap.Sources, []string{"box.ts"}) ||
		!slices.Equal(sourceMap.SourcesContent, []string{typedSource}) {
		t.Errorf("unexpected source map: %+v", sourceMap)
	}
}

func TestTypeScriptETagFollowsTheServedCode(t *testing.T) {
	t.Parallel()
	router, dir := typeScriptRouter(t, map[string]string{"js/a.ts": "export const a: number = 1;\n"})
	first := get(router, "/static/js/a.ts")
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if response := get(router, "/static/js/a.ts", "If-None-Match", etag); response.Code != http.StatusNotModified {
		t.Errorf("unchanged module: status %d, want 304", response.Code)
	}
	writeFixtures(t, dir, map[string]string{"js/a.ts": "export const a: number = 22;\n"})
	second := get(router, "/static/js/a.ts", "If-None-Match", etag)
	if second.Code != http.StatusOK || second.Header().Get("ETag") == etag || !strings.Contains(second.Body.String(), "22") {
		t.Errorf("changed module: status %d, ETag %q, body %q", second.Code, second.Header().Get("ETag"), second.Body.String())
	}
}

func TestTypeScriptIsReadFromTheStaticFolderOnly(t *testing.T) {
	t.Parallel()
	router, _ := typeScriptRouter(t, map[string]string{"js/bad.ts": "export const = ;\n", "js/dir.ts/a.js": "1;\n"})
	for _, target := range []string{"/static/../outside.ts", "/static/%2e%2e/outside.ts",
		"/static/js/%2e%2e%2f%2e%2e%2foutside.ts"} {
		if response := get(router, target); response.Code == http.StatusOK || strings.Contains(response.Body.String(), "secret") {
			t.Errorf("%s: status %d, body %q", target, response.Code, response.Body.String())
		}
	}
	for _, target := range []string{"/static/js/missing.ts", "/static/js/missing.ts.map"} {
		if response := get(router, target); response.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", target, response.Code)
		}
	}
	response := get(router, "/static/js/bad.ts")
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "export") {
		t.Errorf("unreadable module: status %d, body %q", response.Code, response.Body.String())
	}
	if response := get(router, "/static/js/dir.ts/a.js"); response.Code != http.StatusOK {
		t.Errorf("a folder named .ts: status %d", response.Code)
	}
}

func TestModuleListAndScreenVersionCountTypeScript(t *testing.T) {
	t.Parallel()
	router, dir := typeScriptRouter(t, map[string]string{"index.html": "page", "js/app.js": "1;\n"})
	before := router.staticAssetVersion()
	writeFixtures(t, dir, map[string]string{"js/core/a.ts": "export const a = 1;\n"})
	added := router.staticAssetVersion()
	if added == before {
		t.Error("the screen version ignores a new .ts module")
	}
	writeFixtures(t, dir, map[string]string{"js/core/a.ts": "export const a = 22;\n"})
	if router.staticAssetVersion() == added {
		t.Error("the screen version ignores a changed .ts module")
	}
	want := []string{"/static/js/app.js", "/static/js/core/a.ts"}
	if got := router.listStaticModules(); !slices.Equal(got, want) {
		t.Errorf("modules = %v, want %v", got, want)
	}
}
