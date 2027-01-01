package domain

type RejectedEntryRequest struct {
	ThreadID     int64
	SessionID    int64
	MachineID    int64
	BreadcrumbID int64
}
