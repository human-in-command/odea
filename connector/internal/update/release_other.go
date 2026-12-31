//go:build !windows

package update

// No effect outside Windows, where rename replaces the target atomically, even a running executable.
func Release(string) error { return nil }
