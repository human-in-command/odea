package memory

import (
	"net/http"

	memoryapp "odea/server/internal/app/memory"
)

// Handler serves the memory routes.
type Handler struct {
	svc *memoryapp.Service
}

// Register mounts the memory routes on mux and returns their Handler, or nil
// without a service. It mounts no route yet.
func Register(mux *http.ServeMux, svc *memoryapp.Service) *Handler {
	if mux == nil || svc == nil {
		return nil
	}
	return &Handler{svc: svc}
}
