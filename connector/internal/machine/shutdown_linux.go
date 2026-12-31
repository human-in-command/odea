//go:build linux

package machine

import (
	"os"
	"strconv"
)

func Zombie(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	_, c, err := StatFields(string(b))
	return err == nil && len(c) > 0 && c[0] == "Z"
}
