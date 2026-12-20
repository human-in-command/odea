//go:build !linux && !windows

package turnspine

import "syscall"

type turnTargets struct{}

func captureTurnTargets(int) turnTargets          { return turnTargets{} }
func (turnTargets) signalAll(syscall.Signal, int) {}
func (turnTargets) anyAlive(int) bool             { return false }
