package domain

import "time"

type UpdateCheckState string

const (
	UpdateCheckDisabled      UpdateCheckState = "disabled"
	UpdateCheckUnchecked     UpdateCheckState = "unchecked"
	UpdateCheckUpToDate      UpdateCheckState = "up_to_date"
	UpdateCheckAvailable     UpdateCheckState = "update_available"
	UpdateCheckUnavailable   UpdateCheckState = "unavailable"
	UpdateCheckNotComparable UpdateCheckState = "not_comparable"
)

const (
	UpdateCheckPeriod     = 24 * time.Hour
	UpdateCheckStaleAfter = 2 * UpdateCheckPeriod
)

func AllUpdateCheckStates() []UpdateCheckState {
	return []UpdateCheckState{
		UpdateCheckDisabled, UpdateCheckUnchecked, UpdateCheckUpToDate,
		UpdateCheckAvailable, UpdateCheckUnavailable, UpdateCheckNotComparable,
	}
}
