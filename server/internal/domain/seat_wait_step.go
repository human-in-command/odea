package domain

type SeatWaitStep string

const (
	SeatWaitNothing SeatWaitStep = "nothing"
	SeatWaitRemind  SeatWaitStep = "remind"
	SeatWaitMoveUp  SeatWaitStep = "move_up"
	SeatWaitForget  SeatWaitStep = "forget"
)

func AllSeatWaitSteps() []SeatWaitStep {
	return []SeatWaitStep{SeatWaitNothing, SeatWaitRemind, SeatWaitMoveUp, SeatWaitForget}
}

func (value SeatWaitStep) Valid() bool { return inList(value, AllSeatWaitSteps()) }
