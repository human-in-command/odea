package ui

import "odea/server/internal/adapters/httpapi/httpx"

// EnrollmentsResponse is the enrollments list answer; NextCursor is
// always null, Items is [] when empty.
type EnrollmentsResponse struct {
	Items      []httpx.EnrollmentJSON `json:"items"`
	Total      int                    `json:"total"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}
