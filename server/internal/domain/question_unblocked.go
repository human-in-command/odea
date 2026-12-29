package domain

import "odea/shared/apiv3"

type QuestionUnblocked struct {
	RequestID      int64
	Mode           apiv3.QuestionAnswerMode
	Settled        bool
	AnsweredCount  int
	ExpectedCount  int
	MissingHandles []string
}
