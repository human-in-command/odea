package apiv3

type ThreadStep struct {
	AddedAt   string           `json:"added_at"`
	AddedBy   *string          `json:"added_by"`
	Body      string           `json:"body"`
	ID        int64            `json:"id"`
	Status    ThreadStepStatus `json:"status"`
	StatusAt  *string          `json:"status_at"`
	UpdatedAt string           `json:"updated_at"`
}
