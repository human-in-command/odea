//go:build !windows

package providers

import (
	"io/fs"
	"os"

	"odea/connector/internal/contract"
)

func checkPrivateFileMode(vendor string, mode fs.FileMode) error {
	if mode&os.ModeSymlink != 0 {
		return &contract.AccountSecretError{
			Code:   contract.SecretUnsafePermissions,
			Reason: "authentication required: " + vendor + " API key file must not be a symlink",
		}
	}
	if !mode.IsRegular() {
		return &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key path is not a regular file",
		}
	}
	if mode.Perm()&0o077 != 0 {
		return &contract.AccountSecretError{
			Code:   contract.SecretUnsafePermissions,
			Reason: "authentication required: " + vendor + " API key file permissions are too open (must be 0600 or 0400)",
		}
	}
	return nil
}
