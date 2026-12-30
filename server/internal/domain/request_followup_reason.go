package domain

type RequestFollowupReason string

const (
	RequestFollowupReasonHolderAtRest        RequestFollowupReason = "holder_at_rest"
	RequestFollowupReasonHolderOverdue       RequestFollowupReason = "holder_overdue"
	RequestFollowupReasonSuccessorTakeover   RequestFollowupReason = "successor_takeover"
	RequestFollowupReasonRequesterOrphaned   RequestFollowupReason = "requester_orphaned"
	RequestFollowupReasonThreadClosed        RequestFollowupReason = "thread_closed"
	RequestFollowupReasonWithdrawn           RequestFollowupReason = "withdrawn"
	RequestFollowupReasonAnswered            RequestFollowupReason = "answered"
	RequestFollowupReasonNotReceived         RequestFollowupReason = "not_received"
	RequestFollowupReasonNoRecipient         RequestFollowupReason = "no_recipient"
	RequestFollowupReasonPostedBeforeRelease RequestFollowupReason = "posted_before_release"
	RequestFollowupReasonSessionWorking      RequestFollowupReason = "session_working"
	RequestFollowupReasonSessionAsleep       RequestFollowupReason = "session_asleep"
	RequestFollowupReasonSessionCardAnswered RequestFollowupReason = "session_card_answered"
	RequestFollowupReasonRestTooRecent       RequestFollowupReason = "rest_too_recent"
	RequestFollowupReasonAlreadyReminded     RequestFollowupReason = "already_reminded"
)

func AllRequestFollowupReasons() []RequestFollowupReason {
	return []RequestFollowupReason{
		RequestFollowupReasonHolderAtRest, RequestFollowupReasonHolderOverdue,
		RequestFollowupReasonSuccessorTakeover, RequestFollowupReasonRequesterOrphaned,
		RequestFollowupReasonThreadClosed, RequestFollowupReasonWithdrawn,
		RequestFollowupReasonAnswered, RequestFollowupReasonNotReceived,
		RequestFollowupReasonPostedBeforeRelease, RequestFollowupReasonSessionWorking,
		RequestFollowupReasonSessionAsleep, RequestFollowupReasonSessionCardAnswered,
		RequestFollowupReasonRestTooRecent, RequestFollowupReasonAlreadyReminded,
		RequestFollowupReasonNoRecipient,
	}
}

func (r RequestFollowupReason) Valid() bool { return inList(r, AllRequestFollowupReasons()) }
