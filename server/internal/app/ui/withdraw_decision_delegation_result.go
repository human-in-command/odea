package ui

import "time"

type WithdrawDecisionDelegationResult struct {
	DelegationID int64
	WithdrawnAt  time.Time
}
