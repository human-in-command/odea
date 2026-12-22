package memory

import (
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	memoryapp "odea/server/internal/app/memory"
	"odea/shared/apiv3"
)

// Handler serves the memory routes.
type Handler struct {
	svc    *memoryapp.Service
	search *memoryapp.Search
	reads  *httpx.ReadModel
	logger *slog.Logger
}

// Register mounts the memory routes on mux and returns their Handler, or nil
// without a service. The search is mounted only when there is one.
func Register(mux *http.ServeMux, svc *memoryapp.Service, search *memoryapp.Search, reads *httpx.ReadModel, logger *slog.Logger) *Handler {
	if mux == nil || svc == nil {
		return nil
	}
	h := &Handler{svc: svc, search: search, reads: reads, logger: logger}
	mux.HandleFunc("GET "+apiv3.MemoryRecallPath, h.handleRecall)
	if search != nil {
		mux.HandleFunc("GET /api/v3/search", h.handleSearch)
	}
	return h
}

func (h *Handler) handleRecall(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	recall, err := h.svc.Recall(r.Context(), actor, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, recall)
}
