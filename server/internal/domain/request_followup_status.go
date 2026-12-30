package domain

type RequestFollowupStatus string

const (
	RequestFollowupStatusPending    RequestFollowupStatus = "pending"
	RequestFollowupStatusReceived   RequestFollowupStatus = "received"
	RequestFollowupStatusInProgress RequestFollowupStatus = "in_progress"
	RequestFollowupStatusDone       RequestFollowupStatus = "done"
)

func AllRequestFollowupStatuses() []RequestFollowupStatus {
	return []RequestFollowupStatus{
		RequestFollowupStatusPending, RequestFollowupStatusReceived,
		RequestFollowupStatusInProgress, RequestFollowupStatusDone,
	}
}

func (s RequestFollowupStatus) Valid() bool { return inList(s, AllRequestFollowupStatuses()) }
