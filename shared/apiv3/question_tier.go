package apiv3

import "slices"

type QuestionTier string

const (
	QuestionTierTimed      QuestionTier = "timed"
	QuestionTierBlocking   QuestionTier = "blocking"
	QuestionTierNormal     QuestionTier = "normal"
	QuestionTierBackground QuestionTier = "background"
)

func AllQuestionTiers() []QuestionTier {
	return []QuestionTier{QuestionTierTimed, QuestionTierBlocking, QuestionTierNormal, QuestionTierBackground}
}

func (t QuestionTier) Valid() bool {
	return slices.Contains(AllQuestionTiers(), t)
}
