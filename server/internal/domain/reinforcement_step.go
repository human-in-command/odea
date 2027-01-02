package domain

type ReinforcementStep string

const (
	ReinforcementStepNothing   ReinforcementStep = "nothing"
	ReinforcementStepLaunch    ReinforcementStep = "launch"
	ReinforcementStepTellAbove ReinforcementStep = "tell_above"
	ReinforcementStepObserve   ReinforcementStep = "observe"
)

func AllReinforcementSteps() []ReinforcementStep {
	return []ReinforcementStep{ReinforcementStepNothing, ReinforcementStepLaunch, ReinforcementStepTellAbove, ReinforcementStepObserve}
}

func (value ReinforcementStep) Valid() bool { return inList(value, AllReinforcementSteps()) }
