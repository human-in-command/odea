package domain

import "time"

// The question 'may it be ended' is answered here once, for the command line and the interface alike.
// A sleeping session keeps its place in the lists; the end-without-thread loop ends it when no thread is open.

func SessionIsSleeping(endedAt *time.Time, hibernated bool) bool {
	return endedAt != nil && hibernated
}

func SessionEndable(endedAt *time.Time, hibernated bool) bool {
	return endedAt == nil || SessionIsSleeping(endedAt, hibernated)
}
