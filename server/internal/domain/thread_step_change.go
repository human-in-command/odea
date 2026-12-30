package domain

type ThreadStepChange struct {
	Kind         EventKind
	StepIndex    int
	StepID       int64
	Body         string
	PreviousBody string
	From         ThreadStepStatus
	To           ThreadStepStatus
}
