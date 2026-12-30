package ui

import "odea/server/internal/domain"

type DelegatedFreeToolDecider func(state DelegatedFreeToolContext) (domain.DecisionDelegation, error)
