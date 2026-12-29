package domain

type PendingRequestRecipient struct {
	Handle      string
	DisplayName string
	Role        string
	State       PendingRequestRecipientState
}
