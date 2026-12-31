//go:build !windows

package machine

// Outside Windows, POSIX permissions (0700, 0600) protect the single folder:
// nothing to set here.

func ProtectDir(string) error { return nil }

// ProtectedFolder: always "" outside Windows (permissions are checked
// separately).
func ProtectedFolder(string) string { return "" }
