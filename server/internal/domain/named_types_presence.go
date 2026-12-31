package domain

// An unknown value a connector already sent is kept as-is when read; Valid is for input only.
type ActivityState string

const (
	ActivityStateWorking ActivityState = "working"
	ActivityStateWaiting ActivityState = "waiting"
	ActivityStateIdle    ActivityState = "idle"
	ActivityStateUnknown ActivityState = "unknown"
)

func AllActivityStates() []ActivityState {
	return []ActivityState{
		ActivityStateWorking, ActivityStateWaiting,
		ActivityStateIdle, ActivityStateUnknown,
	}
}

func (s ActivityState) Valid() bool { return inList(s, AllActivityStates()) }

// Not PresenceState, which is the presence of a running session.
type HumanPresenceState string

const (
	HumanPresenceStateOnline  HumanPresenceState = "online"
	HumanPresenceStateRecent  HumanPresenceState = "recent"
	HumanPresenceStateOffline HumanPresenceState = "offline"
)

func AllHumanPresenceStates() []HumanPresenceState {
	return []HumanPresenceState{
		HumanPresenceStateOnline, HumanPresenceStateRecent, HumanPresenceStateOffline,
	}
}

func (s HumanPresenceState) Valid() bool { return inList(s, AllHumanPresenceStates()) }
