package httpx

import (
	"log/slog"
	"net/http"

	"odea/server/internal/domain"
)

func NULURLMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, vals := range r.URL.Query() {
			for _, v := range vals {
				if domain.HoldsNUL(v) {
					WriteError(w, r, logger, domain.NULTextRefusal(""))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
