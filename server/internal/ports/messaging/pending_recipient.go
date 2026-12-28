package messaging

type PendingRecipientRow struct {
	RequestID   int64
	Handle      string
	SessionCode string
}
