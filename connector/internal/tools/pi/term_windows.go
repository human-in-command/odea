//go:build windows

package pi

import "odea/connector/internal/tools/turnspine"

// No orderly signal on Windows: turns there never go through a relay.
func terminatePid(pid int) error { return turnspine.StopPid(pid) }
