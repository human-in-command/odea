package domain

// RejectedEntryRequest is what is needed to wake the rejected session.
type RejectedEntryRequest struct {
	ThreadID     int64
	SessionID    int64
	MachineID    int64
	BreadcrumbID int64
}
