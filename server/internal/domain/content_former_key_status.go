package domain

type ContentFormerKeyStatus struct {
	KeyID                string
	RemainingRows        int64
	RemainingAttachments int64
	SafeToRemove         bool
}
