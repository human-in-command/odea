package apiv3

type QuestionUrgency string

const (
	QuestionUrgencyBlocking   QuestionUrgency = "blocking"
	QuestionUrgencyNormal     QuestionUrgency = "normal"
	QuestionUrgencyBackground QuestionUrgency = "background"
)

func AllQuestionUrgencies() []QuestionUrgency {
	return []QuestionUrgency{
		QuestionUrgencyBlocking,
		QuestionUrgencyNormal,
		QuestionUrgencyBackground,
	}
}

func (u QuestionUrgency) Valid() bool {
	switch u {
	case QuestionUrgencyBlocking, QuestionUrgencyNormal, QuestionUrgencyBackground:
		return true
	default:
		return false
	}
}
