package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"odea/server/internal/domain"
)

// --- Helpers ---

func (rt *Router) requireDB() error {
	if !rt.deps.DBReady {
		return fmt.Errorf("database pool not configured")
	}
	return nil
}

// --- 1. Messaging & For You ---

// --- 3. Launches, sessions, machines & subscriptions ---

func httpStatusFromErr(err error) int {
	var ref *domain.Refusal
	if errors.As(err, &ref) && ref.Status > 0 {
		return ref.Status
	}
	return http.StatusInternalServerError
}
