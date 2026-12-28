package domain

type AvailabilityReason string

const (
	AvailabilitySuspended   AvailabilityReason = "suspended"
	AvailabilityOffline     AvailabilityReason = "offline"
	AvailabilityBusy        AvailabilityReason = "busy"
	AvailabilityUnconnected AvailabilityReason = "unconnected"
	AvailabilityPaused      AvailabilityReason = "paused"
	AvailabilityFull        AvailabilityReason = "full"
	// The agents' "preventive" state may come before this one, on purpose: its 5 h threshold drops with running sessions.
	AvailabilityNearlyFull AvailabilityReason = "nearly_full"
	AvailabilityUnmeasured AvailabilityReason = "unmeasured"
	AvailabilityReady      AvailabilityReason = "ready"
)

func AllAvailabilityReasons() []AvailabilityReason {
	return []AvailabilityReason{
		AvailabilitySuspended, AvailabilityOffline, AvailabilityBusy, AvailabilityUnconnected,
		AvailabilityPaused, AvailabilityFull, AvailabilityNearlyFull, AvailabilityUnmeasured,
		AvailabilityReady,
	}
}

func (r AvailabilityReason) Available() bool {
	return r == AvailabilityReady || r == AvailabilityUnmeasured || r == AvailabilityNearlyFull
}

func (r AvailabilityReason) Excluded() bool {
	return r == AvailabilitySuspended || r == AvailabilityOffline || r == AvailabilityUnconnected
}
