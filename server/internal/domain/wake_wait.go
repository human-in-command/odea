package domain

import "errors"

var ErrNoCredit = errors.New("no credit available")

type WakeWaitCause string

const (
	WakeWaitNoCredit   WakeWaitCause = "no_credit"
	WakeWaitSeatLevels WakeWaitCause = "seat_levels"
)

func AllWakeWaitCauses() []WakeWaitCause {
	return []WakeWaitCause{WakeWaitNoCredit, WakeWaitSeatLevels}
}

func (c WakeWaitCause) Valid() bool {
	return c == WakeWaitNoCredit || c == WakeWaitSeatLevels
}

func WakeWaitCauseOf(err error) (WakeWaitCause, bool) {
	if err == nil || errors.Is(err, ErrUnavailable) {
		return "", false
	}
	var waitErr *WakeWaitError
	if errors.As(err, &waitErr) && waitErr.Cause.Valid() {
		return waitErr.Cause, true
	}
	if errors.Is(err, ErrOutsideLevels) {
		return WakeWaitSeatLevels, true
	}
	if errors.Is(err, ErrNoCredit) {
		return WakeWaitNoCredit, true
	}
	return "", false
}
