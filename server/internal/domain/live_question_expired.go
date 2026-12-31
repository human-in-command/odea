package domain

type LiveQuestionExpired struct {
	RequestID int64 `json:"request_id"`
	ThreadID  int64 `json:"thread_id"`
}
