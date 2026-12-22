package memory

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	memoryapp "odea/server/internal/app/memory"
	"odea/shared/apiv3"
)

func TestRegisterWithoutServiceReturnsNil(t *testing.T) {
	t.Parallel()
	if Register(http.NewServeMux(), nil) != nil {
		t.Fatal("Register without service must return nil")
	}
	if Register(nil, memoryapp.NewService(nil, nil)) != nil {
		t.Fatal("Register without mux must return nil")
	}
}

func TestRegisterMountsNoRouteYet(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	if Register(mux, memoryapp.NewService(nil, nil)) == nil {
		t.Fatal("Register with a service must return its handler")
	}
	for _, path := range []string{apiv3.MemorySearchPath, strings.Replace(apiv3.MemoryRecallPath, "{thread_id}", "7", 1)} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if _, pattern := mux.Handler(req); pattern != "" {
			t.Errorf("GET %s is mounted as %q", path, pattern)
		}
	}
}
