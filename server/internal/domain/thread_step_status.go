package domain

import "odea/shared/apiv3"

type ThreadStepStatus = apiv3.ThreadStepStatus

const (
	ThreadStepStatusToDiscuss  = apiv3.ThreadStepStatusToDiscuss
	ThreadStepStatusInProgress = apiv3.ThreadStepStatusInProgress
	ThreadStepStatusDone       = apiv3.ThreadStepStatusDone
)

func AllThreadStepStatuses() []ThreadStepStatus {
	return apiv3.AllThreadStepStatuses()
}
