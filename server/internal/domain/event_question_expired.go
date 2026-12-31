package domain

import "fmt"

type QuestionExpiredEvent struct {
	RequestID  int64               `json:"request_id,omitempty"`
	Answers    int                 `json:"answers,omitempty"`
	Recipients []FeedbackRecipient `json:"recipients,omitempty"`
}

func (QuestionExpiredEvent) Kind() EventKind { return EventKindQuestionExpired }
func (QuestionExpiredEvent) threadEvent()    {}

func (e QuestionExpiredEvent) Required() error { return requireRequestID(e.RequestID) }

func QuestionExpiredText(requestID int64, answers int) string {
	if answers > 0 {
		return fmt.Sprintf("Question #%d reached its time limit with %d answer(s): it is settled, and its author decides what follows.", requestID, answers)
	}
	return fmt.Sprintf("Question #%d expired with no answer: its author decides the fallback.", requestID)
}
