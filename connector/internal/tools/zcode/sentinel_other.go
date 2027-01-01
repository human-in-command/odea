//go:build !linux && !windows

package zcode

import "os/exec"

// Holding is not ported outside Linux and Windows: these actions only compile; Close
// kills the engine process.

func newGroup(*exec.Cmd) {}

func killGroupOf(int) {}

func startRelay(build func() *exec.Cmd) (*exec.Cmd, error) {
	c := build()
	return c, c.Start()
}
