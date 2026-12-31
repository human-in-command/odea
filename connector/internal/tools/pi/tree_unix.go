//go:build !windows

package pi

// The pi bin is a node script with a shebang, exec'd directly: wrapCommand is the identity on POSIX.
func wrapCommand(argv []string, env *[]string) []string { return argv }
