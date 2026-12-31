package domain

type SecretShareApprovalState string

const (
	SecretShareApprovalPending   SecretShareApprovalState = "pending"
	SecretShareApprovalApproved  SecretShareApprovalState = "approved"
	SecretShareApprovalRefused   SecretShareApprovalState = "refused"
	SecretShareApprovalExpired   SecretShareApprovalState = "expired"
	SecretShareApprovalWithdrawn SecretShareApprovalState = "withdrawn"
)
