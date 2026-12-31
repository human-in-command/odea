package zcode

import (
	"strings"
)

// The engine refuses a prompt while a turn of the session runs (seen on session/send).
// Judged on the text, before any retryable: it is a wait whatever it says.
func turnAlreadyRunning(why error) bool {
	return why != nil &&
		strings.Contains(strings.ToLower(why.Error()), "prompt is already running")
}
