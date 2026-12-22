package ui

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) handleUICatalog(w http.ResponseWriter, r *http.Request) {
	if _, err := h.requireUIOperator(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteCatalogResponse(w, r, domain.ActiveModelCatalog())
}
