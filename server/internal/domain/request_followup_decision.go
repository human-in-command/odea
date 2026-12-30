package domain

type RequestFollowupDecision struct {
	Reason    RequestFollowupReason
	Recipient string
}
