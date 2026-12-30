package ui

import "net/http"

// registerObjectActionRoutes wires the UI-owned object action endpoints
// (breadcrumbs listing and remote machine directory browsing).
func (h *Handler) registerObjectActionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/breadcrumbs", h.HandleListBreadcrumbs)
	mux.HandleFunc("POST /api/v3/ui/machines/browse", h.HandleUIMachinesBrowse)
	mux.HandleFunc("POST /api/v3/ui/machines/{machine_id}/tools/{tool}/update", h.handleUIRequestToolUpdate)
}
