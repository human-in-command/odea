package domain

import "odea/shared/apiv3"

type DecisionDelegationStatus = apiv3.DecisionDelegationStatus

const (
	DecisionDelegationStatusActive    = apiv3.DecisionDelegationStatusActive
	DecisionDelegationStatusExpired   = apiv3.DecisionDelegationStatusExpired
	DecisionDelegationStatusWithdrawn = apiv3.DecisionDelegationStatusWithdrawn
)

func AllDecisionDelegationStatuses() []DecisionDelegationStatus {
	return apiv3.AllDecisionDelegationStatuses()
}
