package apiv3

type AvailabilityReason string

const (
	AvailabilitySuspended       AvailabilityReason = "suspended"
	AvailabilityKeyUnusable     AvailabilityReason = "key_unusable"
	AvailabilityOffline         AvailabilityReason = "offline"
	AvailabilityBusy            AvailabilityReason = "busy"
	AvailabilityUnconnected     AvailabilityReason = "unconnected"
	AvailabilityToolUnconfirmed AvailabilityReason = "tool_unconfirmed"
	AvailabilityPaused          AvailabilityReason = "paused"
	AvailabilityFull            AvailabilityReason = "full"
	AvailabilityNearlyFull      AvailabilityReason = "nearly_full"
	AvailabilityUnmeasured      AvailabilityReason = "unmeasured"
	AvailabilityReady           AvailabilityReason = "ready"
)

func (r AvailabilityReason) Available() bool {
	return r == AvailabilityReady || r == AvailabilityUnmeasured || r == AvailabilityNearlyFull
}

func (r AvailabilityReason) Excluded() bool {
	return r == AvailabilitySuspended || r == AvailabilityKeyUnusable || r == AvailabilityOffline || r == AvailabilityUnconnected ||
		r == AvailabilityToolUnconfirmed
}
