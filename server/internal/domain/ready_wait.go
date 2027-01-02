package domain

type ReadyWait struct {
	SeatWait
	For  SeatKey
	Told []int64
}
