package messaging

import "odea/server/internal/domain"

func DetectVolatileGoalHint(goal string) string {
	return domain.DetectVolatileGoalHint(goal)
}
