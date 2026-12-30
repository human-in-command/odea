package apiv3

type ThreadStepInput struct {
	Body   string           `json:"body"`
	ID     *int64           `json:"id,omitempty"`
	Status ThreadStepStatus `json:"status"`
}
