package domain

type QuestionExpiry struct {
	ThreadID        int64
	RequestID       int64
	LineMessageID   int64
	AuthorSessionID *int64
}
