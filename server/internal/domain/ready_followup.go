package domain

type ReadyFollowup struct {
	Step     SeatWaitStep
	Tell     []SeatPlace
	WasAsked bool
	Wait     ReadyWait
}
