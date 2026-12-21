package httpapi

import (
	"errors"
	"net/http"

	"odea/server/internal/domain"
)

// --- 1. Messaging & For You ---

// --- 3. Launches, sessions, machines & subscriptions ---

func httpStatusFromErr(err error) int {
	var ref *domain.Refusal
	if errors.As(err, &ref) && ref.Status > 0 {
		return ref.Status
	}
	return http.StatusInternalServerError
}
