package ui

import "time"

// EndToolAccountParams describes ending a subscription in Odea.
type EndToolAccountParams struct {
	OwnerUserID int64
	AccountID   int64
	EndedAt     time.Time
	EndedBy     string
}
