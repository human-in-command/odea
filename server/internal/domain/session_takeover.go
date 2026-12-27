package domain

// SessionTakeover is one recorded handoff, from a successor session to the
// session it replaced.
type SessionTakeover struct {
	SuccessorID   int64
	SuccessorCode string
	PreviousID    int64
	PreviousCode  string
	PreviousName  string
	PreviousRepo  string
}
