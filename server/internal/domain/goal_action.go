package domain

type GoalAction string

const (
	GoalActionSet      GoalAction = "set"
	GoalActionReplace  GoalAction = "replace"
	GoalActionConfirm  GoalAction = "confirm"
	GoalActionAchieved GoalAction = "achieved"
	GoalActionClear    GoalAction = "clear"
)

func AllGoalActions() []GoalAction {
	return []GoalAction{
		GoalActionSet,
		GoalActionReplace,
		GoalActionConfirm,
		GoalActionAchieved,
		GoalActionClear,
	}
}

func (a GoalAction) Valid() bool { return inList(a, AllGoalActions()) }
