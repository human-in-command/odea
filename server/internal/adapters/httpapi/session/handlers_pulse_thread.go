package session

import (
	"errors"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// pulseThreadFilter reads the optional `thread` parameter and refuses, as the
// thread itself would, a caller who cannot read it. Zero means no filter.
func (h *Handler) pulseThreadFilter(r *http.Request, actor domain.Actor) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("thread"))
	if raw == "" {
		return 0, nil
	}
	threadID, err := httpx.ParsePositiveID(raw, "thread")
	if err != nil {
		return 0, err
	}
	if h.deps.AuthorizeThreadRead == nil {
		return 0, errors.New("pulse: thread access check is not configured")
	}
	if err := h.deps.AuthorizeThreadRead(r.Context(), actor, threadID); err != nil {
		return 0, err
	}
	return threadID, nil
}
