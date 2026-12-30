package apiv3

type DecisionDelegationStatus string

const (
	DecisionDelegationStatusActive    DecisionDelegationStatus = "active"
	DecisionDelegationStatusExpired   DecisionDelegationStatus = "expired"
	DecisionDelegationStatusWithdrawn DecisionDelegationStatus = "withdrawn"
)

func AllDecisionDelegationStatuses() []DecisionDelegationStatus {
	return []DecisionDelegationStatus{
		DecisionDelegationStatusActive,
		DecisionDelegationStatusExpired,
		DecisionDelegationStatusWithdrawn,
	}
}

func (s DecisionDelegationStatus) Valid() bool {
	switch s {
	case DecisionDelegationStatusActive, DecisionDelegationStatusExpired, DecisionDelegationStatusWithdrawn:
		return true
	default:
		return false
	}
}
