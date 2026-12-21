package ui

import "net/http"

// registerMessagingRoutes registers the question answering and reminder routes of the web interface.
func (h *Handler) registerMessagingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v3/ui/answer", h.handleUIAnswerQuestion)
	mux.HandleFunc("POST /api/v3/ui/remind", h.handleUIRemindQuestion)
}
