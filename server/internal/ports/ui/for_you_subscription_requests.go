package ui

import "time"

type UIForYouSubscriptionRequestRow struct {
	RequestID       int64
	RequestState    string
	Label           string
	Provider        string
	Machine         string
	StopsTools      []string
	RequesterHandle string
	ThreadID        *int64
	ExpiresAt       time.Time
	ToolAccountID   int64
	Setting         string
	ValueBefore     string
	Value           string
	Why             string
	Paid            bool
	RequestedAt     time.Time
}
