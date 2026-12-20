package domain

// LaunchBlockerReason is why a connected machine offers no launch (#1039).
type LaunchBlockerReason string

// Reasons a connected machine offers no launch (#1039): the machine is
// reachable, so saying "no machine connected" would be false — the line
// names the machine and what it still lacks instead.
const (
	LaunchBlockerConnectedNoAgent LaunchBlockerReason = "connected_no_agent"
	LaunchBlockerConnectedNoTool  LaunchBlockerReason = "connected_no_accepted_tool"
)

// AllLaunchBlockerReasons returns every launch machine blocker reason.
func AllLaunchBlockerReasons() []LaunchBlockerReason {
	return []LaunchBlockerReason{LaunchBlockerConnectedNoAgent, LaunchBlockerConnectedNoTool}
}

// Valid reports whether r is one of the closed list.
func (r LaunchBlockerReason) Valid() bool { return inList(r, AllLaunchBlockerReasons()) }

// IsFirstThread reports whether this creation is the user's very first
// thread: they have no thread yet, open or closed (#1039). Only then does
// the new-thread form fold to project + question.
func IsFirstThread(hasAnyThread bool) bool {
	return !hasAnyThread
}

// LaunchMachineBlocker returns why a machine cannot launch anything, or ""
// when it can (hasOffer) or the blocker is not a connected machine at all
// (offline: nothing true to say beyond absence). installations counts the
// machine's declared tools, accepted or still awaiting the owner's decision.
func LaunchMachineBlocker(alive bool, installations int, hasOffer bool) LaunchBlockerReason {
	if hasOffer || !alive {
		return ""
	}
	if installations <= 0 {
		return LaunchBlockerConnectedNoAgent
	}
	return LaunchBlockerConnectedNoTool
}
