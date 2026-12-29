package apiv3

type QuestionAnswerMode string

const (
	QuestionAnswerModeAny  QuestionAnswerMode = "any"
	QuestionAnswerModeEach QuestionAnswerMode = "each"
)

func AllQuestionAnswerModes() []QuestionAnswerMode {
	return []QuestionAnswerMode{
		QuestionAnswerModeAny,
		QuestionAnswerModeEach,
	}
}

func (m QuestionAnswerMode) Valid() bool {
	return m == QuestionAnswerModeAny || m == QuestionAnswerModeEach
}

func (m QuestionAnswerMode) Effective() QuestionAnswerMode {
	if m == QuestionAnswerModeEach {
		return QuestionAnswerModeEach
	}
	return QuestionAnswerModeAny
}
