package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncOpenAPIRewritesAndChecks(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "api.go")
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
type pingReply struct{ OK bool ` + "`json:\"ok\"`" + ` }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/ping", rt.ping) }
func (rt *Router) ping(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, pingReply{}) }
`
	if err := os.WriteFile(goFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/apitest\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(dir, "openapi.yaml")
	initial := "openapi: 3.1.0\npaths:\n  /api/v3/ping:\n    get:\n      operationId: get_ping\n      responses: {}\n"
	if err := os.WriteFile(specPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncOpenAPI(dir, specPath, true); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("check before write = %v, want out of date error", err)
	}
	if err := syncOpenAPI(dir, specPath, false); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := syncOpenAPI(dir, specPath, true); err != nil {
		t.Fatalf("check after write failed: %v", err)
	}
}

func TestSyncOpenAPIRewritesAndChecks(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "api.go")
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
type pingReply struct{ OK bool ` + "`json:\"ok\"`" + ` }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/ping", rt.ping) }
func (rt *Router) ping(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, pingReply{}) }
`
	if err := os.WriteFile(goFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/apitest\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(dir, "openapi.yaml")
	initial := "openapi: 3.1.0\npaths:\n  /api/v3/ping:\n    get:\n      operationId: get_ping\n      responses: {}\n"
	if err := os.WriteFile(specPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncOpenAPI(dir, specPath, true); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("check before write = %v, want out of date error", err)
	}
	if err := syncOpenAPI(dir, specPath, false); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := syncOpenAPI(dir, specPath, true); err != nil {
		t.Fatalf("check after write failed: %v", err)
	}
}
