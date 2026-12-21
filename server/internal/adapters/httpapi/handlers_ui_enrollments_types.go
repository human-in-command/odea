package httpapi

import machineshttp "odea/server/internal/adapters/httpapi/machines"

// uiEnrollmentsResponse is the enrollments list answer; NextCursor is
// always null, Items is [] when empty.
type uiEnrollmentsResponse struct {
	Items      []machineshttp.EnrollmentJSON `json:"items"`
	Total      int                           `json:"total"`
	HasMore    bool                          `json:"has_more"`
	NextCursor *string                       `json:"next_cursor"`
}
