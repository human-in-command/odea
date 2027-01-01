//go:build windows

package machine

const shutdownSupported = false

func signalTarget(pid int) int { return pid }

func signalProcess(int, bool) error { return nil }

func Zombie(int) bool { return false }
