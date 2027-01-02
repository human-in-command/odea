package domain

type SeatWorkRequest struct {
	MessageID    int64
	ThreadID     int64
	Subject      string
	IsBeforeLink bool
}
