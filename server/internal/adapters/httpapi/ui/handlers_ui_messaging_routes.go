package ui

import "net/http"

// registerMessagingRoutes registers the question answering and reminder routes of the web interface.
func (h *Handler) registerMessagingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v3/ui/answer", h.handleUIAnswerQuestion)
	mux.HandleFunc("POST /api/v3/ui/remind", h.handleUIRemindQuestion)
	mux.HandleFunc("GET /api/v3/ui/auto-answers", h.handleUIGetAutoAnswers)
	mux.HandleFunc("PUT /api/v3/ui/auto-answers", h.handleUISetAutoAnswers)
	mux.HandleFunc("POST /api/v3/ui/question/{request_id}/hold", h.handleUIHoldQuestion)
	mux.HandleFunc("GET /api/v3/ui/question/{request_id}/correction", h.handleUICorrectionFacts)
	mux.HandleFunc("POST /api/v3/ui/question/{request_id}/correction", h.handleUICorrectAutoAnswer)
}
