package reaper

import "os"

func children() []int {
	return childrenOf(os.Getpid())
}
