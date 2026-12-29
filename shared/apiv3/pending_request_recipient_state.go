package apiv3

type PendingRequestRecipientState string

const (
	PendingRequestRecipientStatePending    PendingRequestRecipientState = "pending"
	PendingRequestRecipientStateInProgress PendingRequestRecipientState = "in_progress"
)
