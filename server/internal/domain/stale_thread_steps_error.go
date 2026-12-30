package domain

type StaleThreadStepsError struct {
	CurrentVersion string
	CurrentSteps   []ThreadStep
	refusal        *Refusal
}

func NewStaleThreadStepsError(currentVersion string, currentSteps []ThreadStep) *StaleThreadStepsError {
	copied := make([]ThreadStep, len(currentSteps))
	copy(copied, currentSteps)
	return &StaleThreadStepsError{
		CurrentVersion: currentVersion,
		CurrentSteps:   copied,
		refusal:        StaleThreadStepsVersion(currentVersion, ThreadStepsToWire(copied, nil)),
	}
}

func (e *StaleThreadStepsError) Error() string {
	return e.refusal.Error()
}

func (e *StaleThreadStepsError) Unwrap() error {
	return e.refusal
}
