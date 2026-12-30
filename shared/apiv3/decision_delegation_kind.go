package apiv3

import "strings"

type DecisionDelegationKind string

const (
	DecisionDelegationAcceptFreeTool DecisionDelegationKind = "accept_free_tool"
)

func AllDecisionDelegationKinds() []DecisionDelegationKind {
	return []DecisionDelegationKind{
		DecisionDelegationAcceptFreeTool,
	}
}

func (k DecisionDelegationKind) Valid() bool {
	return k == DecisionDelegationAcceptFreeTool
}

func ParseDecisionDelegationKind(raw string) (DecisionDelegationKind, bool) {
	kind := DecisionDelegationKind(strings.ToLower(strings.TrimSpace(raw)))
	if !kind.Valid() {
		return "", false
	}
	return kind, true
}
