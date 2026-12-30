package domain

import (
	"fmt"
	"time"

	"odea/shared/apiv3"
)

const DefaultGoalReviewRefuseAt = 10

func GoalReviewRefused(reminded, refuseAt int) bool {
	return refuseAt > 0 && reminded >= refuseAt
}

func AnswersHuman(kind, answeredAuthorType string) bool {
	return kind == MessageKindMessage && (IsHumanAgentType(answeredAuthorType) || IsGatewayAgentType(answeredAuthorType))
}

func GoalReviewRequired(threadID int64, goal string, reviewedAt time.Time, reminded int) error {
	return Conflict(
		apiv3.CodeGoalReviewRequired,
		fmt.Sprintf("%d reminders went by without a review of the goal of thread %d, last reviewed %s: %q. Nothing is recorded.",
			reminded, threadID, reviewedAt.UTC().Format("2006-01-02"), goal),
		fmt.Sprintf("Change it with `odea goal %d \"<stable deliverable or scope>\"`, or confirm it still holds with `odea goal %d --confirm`, then send again.",
			threadID, threadID),
	).WithDetail("thread_id", threadID)
}
