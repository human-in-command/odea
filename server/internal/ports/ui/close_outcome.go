package ui

import "odea/server/internal/domain"

type CloseUIQuestionOutcome struct {
	SystemMessageID int64
	AlreadyResolved bool
	NotRecipient    bool
	Settled         bool
	Withdrawn       bool
	AnswerState     *domain.QuestionAnswerState
}
