package domain

type SeatWaitStep string

const (
	SeatWaitNothing SeatWaitStep = "nothing"
	SeatWaitRemind  SeatWaitStep = "remind"
	SeatWaitMoveUp  SeatWaitStep = "move_up"
)

func AllSeatWaitSteps() []SeatWaitStep {
	return []SeatWaitStep{SeatWaitNothing, SeatWaitRemind, SeatWaitMoveUp}
}

func (value SeatWaitStep) Valid() bool { return inList(value, AllSeatWaitSteps()) }
