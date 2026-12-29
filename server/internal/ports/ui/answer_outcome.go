package ui

import "odea/server/internal/domain"

// AnswerUIQuestionOutcome is the atomic outcome of AnswerUIQuestionTx.
type AnswerUIQuestionOutcome struct {
	ReplyMessageID  int64
	AlreadyResolved bool
	NotRecipient    bool
	Settled         bool
	AnswerState     *domain.QuestionAnswerState
}
