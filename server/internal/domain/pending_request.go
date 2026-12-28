package domain

// PendingRequest groups the recipients of one open request blocking a close.
type PendingRequest struct {
	RequestID  int64
	Recipients []string
}
