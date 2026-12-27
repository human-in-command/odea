package contract

type ReportsScopedExhaustedPlan interface {
	OnScopedPlanExhausted(fn func(OutOfCreditEvent))
}
