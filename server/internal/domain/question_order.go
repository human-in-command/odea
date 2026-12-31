package domain

import (
	"cmp"
	"slices"
	"time"

	"odea/shared/apiv3"
)

type ForYouRank struct {
	Urgency    apiv3.QuestionUrgency
	ExpiresAt  *time.Time
	RemindBack bool
}

func (r ForYouRank) Tier() apiv3.QuestionTier {
	switch {
	case r.ExpiresAt != nil:
		return apiv3.QuestionTierTimed
	case r.Urgency == apiv3.QuestionUrgencyBlocking:
		return apiv3.QuestionTierBlocking
	case r.Urgency == apiv3.QuestionUrgencyBackground:
		return apiv3.QuestionTierBackground
	default:
		return apiv3.QuestionTierNormal
	}
}

func CompareForYouQuestions(left, right ForYouRank) int {
	leftTier, rightTier := left.Tier(), right.Tier()
	if leftTier != rightTier {
		tiers := apiv3.AllQuestionTiers()
		return cmp.Compare(slices.Index(tiers, leftTier), slices.Index(tiers, rightTier))
	}
	switch leftTier {
	case apiv3.QuestionTierTimed:
		return left.ExpiresAt.Compare(*right.ExpiresAt)
	case apiv3.QuestionTierBackground:
		return 0
	}
	if left.RemindBack == right.RemindBack {
		return 0
	}
	if left.RemindBack {
		return -1
	}
	return 1
}
