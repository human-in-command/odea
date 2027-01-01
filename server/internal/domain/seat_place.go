package domain

type SeatPlace struct {
	HoldID    int64
	Seat      SeatKey
	SessionID int64
	IsAwake   bool
}
