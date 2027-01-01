package content

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
)

func refusesOlder(r *http.Request) bool {
	return r.URL.Query().Get("keep_version") != "true"
}

func (h *Handler) readerRound(w http.ResponseWriter, r *http.Request) (*int, bool) {
	if !strings.HasPrefix(r.URL.Path, "/api/v3/ui/") || !r.URL.Query().Has("round") {
		return nil, true
	}
	n, err := httpx.ParsePositiveInt(r.URL.Query().Get("round"), "round")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return nil, false
	}
	return &n, true
}
