package domain

type ReinforcementIdleStep string

const (
	ReinforcementIdleNothing ReinforcementIdleStep = "nothing"
	ReinforcementIdleClear   ReinforcementIdleStep = "clear"
	ReinforcementIdleMark    ReinforcementIdleStep = "mark"
	ReinforcementIdleStop    ReinforcementIdleStep = "stop"
)

func AllReinforcementIdleSteps() []ReinforcementIdleStep {
	return []ReinforcementIdleStep{
		ReinforcementIdleNothing,
		ReinforcementIdleClear,
		ReinforcementIdleMark,
		ReinforcementIdleStop,
	}
}

func (value ReinforcementIdleStep) Valid() bool { return inList(value, AllReinforcementIdleSteps()) }
