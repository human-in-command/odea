package domain

type QuestionExpiredEvent struct {
	RequestID int64 `json:"request_id,omitempty"`
}

func (QuestionExpiredEvent) Kind() EventKind { return EventKindQuestionExpired }
func (QuestionExpiredEvent) threadEvent()    {}

func (e QuestionExpiredEvent) Required() error { return requireRequestID(e.RequestID) }
