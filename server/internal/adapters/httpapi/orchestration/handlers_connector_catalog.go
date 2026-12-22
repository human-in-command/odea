package orchestration

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) handleConnectorCatalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger); !ok {
		return
	}
	httpx.WriteCatalogResponse(w, r, domain.ActiveModelCatalog())
}
