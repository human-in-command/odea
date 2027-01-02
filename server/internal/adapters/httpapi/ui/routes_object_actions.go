package ui

import "net/http"

func (h *Handler) registerObjectActionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/breadcrumbs", h.HandleListBreadcrumbs)
	mux.HandleFunc("POST /api/v3/ui/machines/browse", h.HandleUIMachinesBrowse)
	mux.HandleFunc("POST /api/v3/ui/machines/{machine_id}/tools/{tool}/update", h.handleUIRequestToolUpdate)
	mux.HandleFunc("POST /api/v3/ui/machines/{machine_id}/tools/{tool}/active-major", h.handleUISetActiveMajor)
}
