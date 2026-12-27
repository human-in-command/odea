package domain

type AllowanceState string

const (
	AllowanceStatePaused     AllowanceState = "paused"
	AllowanceStateExhausted  AllowanceState = "exhausted"
	AllowanceStateNearlyFull AllowanceState = "nearly_full"
	AllowanceStateOpen       AllowanceState = "open"
	AllowanceStateUnmeasured AllowanceState = "unmeasured"
)

func AllAllowanceStates() []AllowanceState {
	return []AllowanceState{
		AllowanceStatePaused, AllowanceStateExhausted, AllowanceStateNearlyFull,
		AllowanceStateOpen, AllowanceStateUnmeasured,
	}
}

func AllowanceStateOf(allowance SubscriptionAllowance, paused bool) AllowanceState {
	switch {
	case paused:
		return AllowanceStatePaused
	case !allowance.MeasureKnown():
		return AllowanceStateUnmeasured
	}
	switch allowance.Kind {
	case AllowanceKindPlan:
		if *allowance.UsedShare >= WallThreshold {
			return AllowanceStateExhausted
		}
		if *allowance.UsedShare >= PreventiveThreshold {
			return AllowanceStateNearlyFull
		}
	case AllowanceKindCredit:
		if *allowance.RemainingAmount <= 0 {
			return AllowanceStateExhausted
		}
	case AllowanceKindSlots:
		if allowance.AvailableSlots != nil && *allowance.AvailableSlots <= 0 {
			return AllowanceStateExhausted
		}
	}
	return AllowanceStateOpen
}
