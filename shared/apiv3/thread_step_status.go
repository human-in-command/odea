package apiv3

type ThreadStepStatus string

const (
	ThreadStepStatusToDiscuss  ThreadStepStatus = "to_discuss"
	ThreadStepStatusInProgress ThreadStepStatus = "in_progress"
	ThreadStepStatusDone       ThreadStepStatus = "done"
)

func AllThreadStepStatuses() []ThreadStepStatus {
	return []ThreadStepStatus{
		ThreadStepStatusToDiscuss,
		ThreadStepStatusInProgress,
		ThreadStepStatusDone,
	}
}

func (s ThreadStepStatus) Valid() bool {
	switch s {
	case ThreadStepStatusToDiscuss, ThreadStepStatusInProgress, ThreadStepStatusDone:
		return true
	default:
		return false
	}
}
