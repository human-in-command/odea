package contract

const (
	SecretMissing           = "missing"
	SecretUnsafePermissions = "unsafe_permissions"
	SecretUnreadable        = "unreadable"
	SecretMismatch          = "fingerprint_mismatch"
	SecretUnknownAccount    = "unknown_account"
)

type AccountSecretError struct {
	Code   string
	Reason string
}

func (err *AccountSecretError) Error() string {
	if err == nil {
		return ""
	}
	return err.Reason
}
