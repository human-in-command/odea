package reaper

import "os"

// children: the pids whose parent is this process (`/proc/<pid>/stat`, 4th
// field).
func children() []int {
	return childrenOf(os.Getpid())
}
