package domain

type SessionTakeover struct {
	SuccessorID   int64
	SuccessorCode string
	PreviousID    int64
	PreviousCode  string
	PreviousName  string
	PreviousRepo  string
}
