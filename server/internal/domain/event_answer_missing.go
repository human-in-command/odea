package domain

type AnswerMissingEvent struct {
	ThreadID int64    `json:"thread_id"`
	Seats    []string `json:"seats,omitempty"`
	Owner    bool     `json:"owner,omitempty"`
}

func (AnswerMissingEvent) Kind() EventKind { return EventKindAnswerMissing }
func (AnswerMissingEvent) threadEvent()    {}

func (missing AnswerMissingEvent) Required() error {
	if missing.ThreadID <= 0 {
		return ErrIncompleteEvent
	}
	return nil
}
