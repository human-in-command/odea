package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (rt *Router) listStaticStylesheets() []string {
	dir := strings.TrimSpace(rt.deps.StaticDir)
	if dir != "" {
		entries, err := os.ReadDir(filepath.Join(dir, "css"))
		if err == nil {
			out := make([]string, 0, len(entries))
			for _, e := range entries {
				if !e.IsDir() && isStylesheet(e.Name()) {
					out = append(out, "/static/css/"+e.Name())
				}
			}
			sort.Strings(out)
			return out
		}
	}
	return []string{
		"/static/css/copy.css",
		"/static/css/decks-changes.css",
		"/static/css/participants-modal.css",
		"/static/css/permissions.css",
		"/static/css/plans-ribbon.css",
		"/static/css/readers.css",
		"/static/css/repositories.css",
		"/static/css/sketch.css",
		"/static/css/thread-gateway.css",
		"/static/css/thread-right-column.css",
		"/static/css/unified-document.css",
	}
}

func isStylesheet(name string) bool {
	return strings.HasSuffix(name, ".css")
}

// staticAssetVersion computes a deterministic 12-hex fingerprint of the static
// UI shell (index.html, odea.css, css/*.css, js/**/*.{js,ts}) so /api/v3/ui/version
// changes immediately whenever front-end assets are updated on disk.
func (rt *Router) staticAssetVersion() string {
	dir := strings.TrimSpace(rt.deps.StaticDir)
	if dir == "" {
		return ""
	}
	var files []string
	for _, top := range []string{"index.html", "odea.css"} {
		if st, err := os.Stat(filepath.Join(dir, top)); err == nil && !st.IsDir() {
			files = append(files, top)
		}
	}
	for _, sub := range []struct {
		dir       string
		match     func(name string) bool
		recursive bool
	}{
		{dir: "css", match: isStylesheet, recursive: false},
		{dir: "js", match: isScreenModule, recursive: true},
	} {
		subDir := filepath.Join(dir, sub.dir)
		if !sub.recursive {
			entries, err := os.ReadDir(subDir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() && sub.match(e.Name()) {
					files = append(files, sub.dir+"/"+e.Name())
				}
			}
			continue
		}
		if info, err := os.Stat(subDir); err != nil || !info.IsDir() {
			continue
		}
		var walked []string
		err := filepath.WalkDir(subDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !sub.match(d.Name()) {
				return nil
			}
			rel, relErr := filepath.Rel(dir, p)
			if relErr != nil {
				return relErr
			}
			walked = append(walked, filepath.ToSlash(rel))
			return nil
		})
		if err == nil {
			files = append(files, walked...)
		}
	}
	if len(files) == 0 {
		return ""
	}
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(h, "%s:%d:%d\n", rel, st.Size(), st.ModTime().UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}
