package domain

import "odea/shared/apiv3"

type DecisionDelegationKind = apiv3.DecisionDelegationKind

const (
	DecisionDelegationAcceptFreeTool = apiv3.DecisionDelegationAcceptFreeTool
)

func AllDecisionDelegationKinds() []DecisionDelegationKind {
	return apiv3.AllDecisionDelegationKinds()
}

func ParseDecisionDelegationKind(raw string) (DecisionDelegationKind, bool) {
	return apiv3.ParseDecisionDelegationKind(raw)
}
