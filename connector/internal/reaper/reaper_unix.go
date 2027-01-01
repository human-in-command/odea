//go:build !windows

package reaper

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func childrenOf(parent int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if p, _, ok := Stat(pid); ok && p == parent {
			out = append(out, pid)
		}
	}
	return out
}

// The command name can contain spaces and parentheses: the fields are read after the last `)`.
func Stat(pid int) (parent int, currentState string, ok bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, "", false
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, "", false
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 2 {
		return 0, "", false
	}
	parent, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, "", false
	}
	return parent, fields[0], true
}

// ECHILD means the child was already reaped elsewhere: it is removed silently.
func waitNonBlocking(pid int) bool {
	var ws syscall.WaitStatus
	for {
		p, err := syscall.Wait4(pid, &ws, syscall.WNOHANG, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return errors.Is(err, syscall.ECHILD)
		}
		return p == pid
	}
}
