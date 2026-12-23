package domain

import "time"

// AutoHandoffsPerOwnerPerMinute is how many automatic handoffs one owner may
// start in a minute. The pace belongs to the owner: one owner's handoffs never
// delay another owner's.
const AutoHandoffsPerOwnerPerMinute = 1

// AutoHandoffPaceInterval is the least time between two automatic handoffs of
// the same owner, derived from AutoHandoffsPerOwnerPerMinute.
const AutoHandoffPaceInterval = time.Minute / AutoHandoffsPerOwnerPerMinute

// AutoHandoffPaceWaits reports whether an owner's pace still holds at now.
// lastOwnerAutoAt is the request time of that owner's most recent automatic
// handoff, nil when the owner has none.
func AutoHandoffPaceWaits(lastOwnerAutoAt *time.Time, now time.Time) bool {
	return lastOwnerAutoAt != nil && now.Before(lastOwnerAutoAt.Add(AutoHandoffPaceInterval))
}
