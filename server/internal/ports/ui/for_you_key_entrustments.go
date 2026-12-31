package ui

import "time"

type UIForYouKeyEntrustmentRow struct {
	RequestID       int64
	RequestState    string
	Label           string
	Provider        string
	Machine         string
	StopsTools      []string
	RequesterHandle string
	ThreadID        *int64
	ExpiresAt       time.Time
	RequestedAt     time.Time
}
