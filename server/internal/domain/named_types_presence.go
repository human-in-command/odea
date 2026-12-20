package domain

// ActivityState is the measured activity of a session, as a connector reports
// it and NormalizeActivityState canonicalizes it. An unknown value a connector
// already sent is kept as-is when read; Valid is for input only.
type ActivityState string

// Activity states.
const (
	ActivityStateWorking ActivityState = "working"
	ActivityStateWaiting ActivityState = "waiting"
	ActivityStateIdle    ActivityState = "idle"
	ActivityStateUnknown ActivityState = "unknown"
)

// AllActivityStates returns every activity state.
func AllActivityStates() []ActivityState {
	return []ActivityState{
		ActivityStateWorking, ActivityStateWaiting,
		ActivityStateIdle, ActivityStateUnknown,
	}
}

// Valid reports whether s is one of the closed list.
func (s ActivityState) Valid() bool { return inList(s, AllActivityStates()) }

// HumanPresenceState is the self-declared presence of a signed-in human in the
// interface. It is not PresenceState, which is a running session's presence.
type HumanPresenceState string

// Human presence states.
const (
	HumanPresenceStateOnline  HumanPresenceState = "online"
	HumanPresenceStateRecent  HumanPresenceState = "recent"
	HumanPresenceStateOffline HumanPresenceState = "offline"
)

// AllHumanPresenceStates returns every human presence state.
func AllHumanPresenceStates() []HumanPresenceState {
	return []HumanPresenceState{
		HumanPresenceStateOnline, HumanPresenceStateRecent, HumanPresenceStateOffline,
	}
}

// Valid reports whether s is one of the closed list.
func (s HumanPresenceState) Valid() bool { return inList(s, AllHumanPresenceStates()) }

// GatewayPresenceState is the seen-state of a code gateway (guest) presence.
type GatewayPresenceState string

// Gateway presence states.
const (
	GatewayPresenceStateNever  GatewayPresenceState = "never"
	GatewayPresenceStateActive GatewayPresenceState = "active"
	GatewayPresenceStateSeen   GatewayPresenceState = "seen"
	GatewayPresenceStateSilent GatewayPresenceState = "silent"
)

// AllGatewayPresenceStates returns every gateway presence state.
func AllGatewayPresenceStates() []GatewayPresenceState {
	return []GatewayPresenceState{
		GatewayPresenceStateNever, GatewayPresenceStateActive,
		GatewayPresenceStateSeen, GatewayPresenceStateSilent,
	}
}

// Valid reports whether s is one of the closed list.
func (s GatewayPresenceState) Valid() bool { return inList(s, AllGatewayPresenceStates()) }
