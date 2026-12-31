package reaper

import (
	"os"

	"odea/connector/internal/machine"
)

func children() []int {
	return machine.Children(os.Getpid())
}
