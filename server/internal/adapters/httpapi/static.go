package httpapi

import (
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"odea/server/internal/adapters/typescript"
)

func init() {
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// uiContentSecurityPolicy restricts the main UI and guest gateway pages to
// self-hosted assets and disallows framing. The four style-src SHA-256 hashes
// match the frozen <style> blocks injected at load time by the vendored 3D
// graph library (empty element on insertion, tooltip, nav info, graph cursors).
const uiContentSecurityPolicy = "default-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data: https:; " +
	"style-src 'self' " +
	"'sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=' " +
	"'sha256-9xjtvxMT1ApHlgn9ohbh2FNfvK5Tqtzy94BjfXBeMSY=' " +
	"'sha256-yfc2FhpkFR0EAy3T+zDsaAFGXSP9B3ELNvaJKDzNhkk=' " +
	"'sha256-0/4q5IwejFb2zgHlQwwtwmGHS8ZbXE1kmz/TkRFlZ7M='; " +
	"font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// formerScreens maps legacy or localized screen roots to their canonical SPA root.
var formerScreens = map[string]string{
	"pourtoi":        "",
	"pour-toi":       "",
	"for-you":        "",
	"reseau":         "network",
	"consommation":   "usage",
	"fils":           "threads",
	"enrolements":    "machines",
	"enrollments":    "machines",
	"machine-tokens": "machines",
	"postes":         "machines",
	"depots":         "projects",
	"repositories":   "projects",
	"personnes":      "people",
	"teams":          "people",
	"equipes":        "people",
	"connexions":     "logins",
}

func isReservedPath(path string) bool {
	for _, prefix := range []string{
		"/api", "/v2", "/static", "/docs", "/redoc", "/openapi.json",
		"/sw.js", "/favicon.ico", "/guest", "/gateway", "/passerelle", "/healthz", "/readyz", "/metrics",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func (rt *Router) registerStaticRoutes() {
	absDir, ok := rt.staticRoot()
	if !ok {
		return
	}
	indexHandler := spaIndexHandler(filepath.Join(absDir, "index.html"))
	rt.registerAssetRoutes(absDir)
	rt.registerGuestRoutes(absDir)
	rt.registerPWAIconRoutes(absDir)
	rt.registerPWAFileRoutes(absDir)
	rt.registerVendor3DRoute(absDir)
	rt.registerFormerScreenRoutes()
	rt.registerSPARoutes(indexHandler)
	// Optional PWA service worker when present in staticDir/pwa/sw.js.
	if file, ok := optionalFile(filepath.Join(absDir, "pwa", "sw.js"),
		"Content-Type", "text/javascript; charset=utf-8", "Cache-Control", "no-cache"); ok {
		rt.mux.Handle("GET /sw.js", file)
	}
}

// staticRoot returns the absolute static folder, when one is configured and present.
func (rt *Router) staticRoot() (string, bool) {
	dir := strings.TrimSpace(rt.deps.StaticDir)
	if dir == "" {
		return "", false
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", false
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	return absDir, true
}

// optionalFile serves one file when it exists at start-up. headers are name and
// value pairs; nosniff is always set.
func optionalFile(path string, headers ...string) (http.Handler, bool) {
	if _, err := os.Stat(path); err != nil {
		return nil, false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, path)
	}), true
}

func (rt *Router) registerAssetRoutes(absDir string) {
	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir(absDir)))
	typeScript := typescript.NewServer(absDir, rt.deps.Logger)
	staticHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/static/vendor/") || strings.HasPrefix(r.URL.Path, "/static/fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=604800")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if strings.HasSuffix(r.URL.Path, ".mjs") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		if typeScript.Serve(w, r, strings.TrimPrefix(r.URL.Path, "/static")) {
			return
		}
		fileServer.ServeHTTP(w, r)
	})
	// In Go's net/http ServeMux, a GET pattern matches both GET and HEAD.
	rt.mux.Handle("GET /static/", staticHandler)
}

// setPageHeaders sets the headers of an HTML page of the UI or the guest gateway.
func setPageHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", uiContentSecurityPolicy)
}

func spaIndexHandler(indexPath string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(indexPath); err != nil {
			http.NotFound(w, r)
			return
		}
		setPageHeaders(w)
		http.ServeFile(w, r, indexPath)
	})
}

// registerGuestRoutes serves the guest gateway page (canonical /guest, /guest/
// and legacy /passerelle, /passerelle/).
func (rt *Router) registerGuestRoutes(absDir string) {
	guestIndexPath := filepath.Join(absDir, "guest", "index.html")
	if _, err := os.Stat(guestIndexPath); err != nil {
		return
	}
	guestHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setPageHeaders(w)
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		http.ServeFile(w, r, guestIndexPath)
	})
	rt.mux.Handle("GET /guest", guestHandler)
	rt.mux.Handle("GET /guest/{$}", guestHandler)
	rt.mux.Handle("GET /passerelle", guestHandler)
	rt.mux.Handle("GET /passerelle/{$}", guestHandler)
}

// registerPWAIconRoutes serves staticDir/pwa/icons/, referenced under
// /static/icons/, and the favicon it holds.
func (rt *Router) registerPWAIconRoutes(absDir string) {
	pwaIconsDir := filepath.Join(absDir, "pwa", "icons")
	info, err := os.Stat(pwaIconsDir)
	if err != nil || !info.IsDir() {
		return
	}
	iconsServer := http.StripPrefix("/static/icons/", http.FileServer(http.Dir(pwaIconsDir)))
	rt.mux.Handle("GET /static/icons/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=604800")
		iconsServer.ServeHTTP(w, r)
	}))
	if file, ok := optionalFile(filepath.Join(pwaIconsDir, "favicon-32.png"),
		"Content-Type", "image/png", "Cache-Control", "public, max-age=604800"); ok {
		rt.mux.Handle("GET /favicon.ico", file)
	}
}

// registerPWAFileRoutes serves the manifest and the service worker removal script.
func (rt *Router) registerPWAFileRoutes(absDir string) {
	pwaDir := filepath.Join(absDir, "pwa")
	info, err := os.Stat(pwaDir)
	if err != nil || !info.IsDir() {
		return
	}
	if file, ok := optionalFile(filepath.Join(pwaDir, "manifest.webmanifest"),
		"Content-Type", "application/manifest+json", "Cache-Control", "public, max-age=3600"); ok {
		rt.mux.Handle("GET /static/manifest.webmanifest", file)
	}
	if file, ok := optionalFile(filepath.Join(pwaDir, "sw-removal.js"),
		"Content-Type", "text/javascript; charset=utf-8", "Cache-Control", "no-cache"); ok {
		rt.mux.Handle("GET /api/v3/ui/sw.js", file)
	}
}

// registerVendor3DRoute serves the bundled 3D network script, which lives at
// vendor/agora-3d.vendor.js.
func (rt *Router) registerVendor3DRoute(absDir string) {
	if file, ok := optionalFile(filepath.Join(absDir, "vendor", "agora-3d.vendor.js"),
		"Content-Type", "text/javascript; charset=utf-8", "Cache-Control", "public, max-age=604800"); ok {
		rt.mux.Handle("GET /static/vendor/agora-3d.js", file)
	}
}

// registerFormerScreenRoutes adds temporary 307 redirects for former screen paths.
func (rt *Router) registerFormerScreenRoutes() {
	for head, targetRoot := range formerScreens {
		redirectHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dest := formerScreenTarget(head, targetRoot, r.PathValue("rest"))
			if r.URL.RawQuery != "" {
				dest += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, dest, http.StatusTemporaryRedirect)
		})
		rt.mux.Handle("GET /"+head, redirectHandler)
		rt.mux.Handle("GET /"+head+"/{rest...}", redirectHandler)
	}
}

// formerScreenTarget returns the canonical path of a former screen path.
func formerScreenTarget(head, targetRoot, rest string) string {
	parts := make([]string, 0, 4)
	if targetRoot != "" {
		parts = append(parts, targetRoot)
	}
	for _, seg := range strings.Split(rest, "/") {
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	if head == "fils" && len(parts) == 3 && parts[2] == "fichiers" {
		parts[2] = "files"
	}
	return "/" + strings.Join(parts, "/")
}

// registerSPARoutes serves index.html on all web UI SPA entry points without
// shadowing /api/v3/*.
func (rt *Router) registerSPARoutes(indexHandler http.Handler) {
	spaRoots := []string{
		"ui",
		"threads",
		"projects",
		"documents",
		"decks",
		"network",
		"usage",
		"consumption",
		"sessions",
		"subscriptions",
		"machines",
		"people",
		"logins",
		"activity",
		"settings",
		"admin",
		"admin-token",
		"document",
		"go",
	}
	rt.mux.Handle("GET /{$}", indexHandler)
	for _, root := range spaRoots {
		rt.mux.Handle("GET /"+root, indexHandler)
		rt.mux.Handle("GET /"+root+"/{path...}", indexHandler)
	}
}

func isScreenModule(name string) bool {
	return strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".ts")
}

// listStaticModules returns the sorted /static/js/<relpath> POSIX paths currently
// present under StaticDir so the service worker precaches the live module set
// across deployments that add, rename, or remove ES modules.
func (rt *Router) listStaticModules() []string {
	dir := strings.TrimSpace(rt.deps.StaticDir)
	if dir == "" {
		return []string{}
	}
	jsDir := filepath.Join(dir, "js")
	info, err := os.Stat(jsDir)
	if err != nil || !info.IsDir() {
		return []string{}
	}
	var out []string
	if err := filepath.WalkDir(jsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !isScreenModule(d.Name()) {
			return nil
		}
		rel, relErr := filepath.Rel(jsDir, p)
		if relErr != nil {
			return relErr
		}
		out = append(out, "/static/js/"+filepath.ToSlash(rel))
		return nil
	}); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	sort.Strings(out)
	return out
}
