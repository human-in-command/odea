package local

type ProtectionStatus string

const (
	ProtectionNone       ProtectionStatus = "none"
	ProtectionProtected  ProtectionStatus = "protected"
	ProtectionUnreadable ProtectionStatus = "unreadable"
)
