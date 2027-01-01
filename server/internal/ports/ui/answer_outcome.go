package ui

import "odea/server/internal/domain"

type AnswerUIQuestionOutcome struct {
	ReplyMessageID  int64
	AlreadyResolved bool
	NotRecipient    bool
	Settled         bool
	AnswerState     *domain.QuestionAnswerState
}
