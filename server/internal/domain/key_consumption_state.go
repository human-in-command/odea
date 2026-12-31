package domain

type KeyConsumptionState string

const (
	KeyConsumptionMeasured   KeyConsumptionState = "measured"
	KeyConsumptionNeverUsed  KeyConsumptionState = "never_used"
	KeyConsumptionUnreadable KeyConsumptionState = "unreadable"
)

func AllKeyConsumptionStates() []KeyConsumptionState {
	return []KeyConsumptionState{KeyConsumptionMeasured, KeyConsumptionNeverUsed, KeyConsumptionUnreadable}
}
