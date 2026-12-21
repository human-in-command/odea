package ui

import (
	"errors"
	"net/http"

	"odea/server/internal/domain"
)

func httpStatusFromErr(err error) int {
	var ref *domain.Refusal
	if errors.As(err, &ref) && ref.Status > 0 {
		return ref.Status
	}
	return http.StatusInternalServerError
}
