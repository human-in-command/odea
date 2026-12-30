package domain

type RequestFollowupRole string

const (
	RequestFollowupRoleHolder    RequestFollowupRole = "holder"
	RequestFollowupRoleRequester RequestFollowupRole = "requester"
)

func (r RequestFollowupReason) Role() RequestFollowupRole {
	if r == RequestFollowupReasonRequesterOrphaned {
		return RequestFollowupRoleRequester
	}
	return RequestFollowupRoleHolder
}
