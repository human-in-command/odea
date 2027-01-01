package domain

type SeatRequestPass struct {
	OwnerUserID  int64
	MessageIDs   []int64
	FromSessions []int64
	ToSession    int64
}
