//go:build !linux

package machine

// Outside Linux there is no systemd control group to leave: the command runs as is.
// On Windows the job is left by a process creation flag, not by the command line.
func OutsideService(cmd []string, _ string) []string { return cmd }
