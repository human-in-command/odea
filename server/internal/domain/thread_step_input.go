package domain

type ThreadStepInput struct {
	ID     *int64
	Body   string
	Status ThreadStepStatus
}
