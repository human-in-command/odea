package apiv3

type LingerState string

const (
	LingerActive        LingerState = "active"
	LingerInactive      LingerState = "inactive"
	LingerNotApplicable LingerState = "not_applicable"
)

func AllLingerStates() []LingerState {
	return []LingerState{LingerActive, LingerInactive, LingerNotApplicable}
}
