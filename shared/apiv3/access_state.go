package apiv3

import "slices"

type AccessState string

const (
	AccessStateReady     AccessState = "ready"
	AccessStateMissing   AccessState = "missing"
	AccessStateExpired   AccessState = "expired"
	AccessStateRefused   AccessState = "refused"
	AccessStateExhausted AccessState = "exhausted"
	AccessStateOffline   AccessState = "offline"
	AccessStateUnknown   AccessState = "unknown"
)

func AllAccessStates() []AccessState {
	return []AccessState{
		AccessStateReady,
		AccessStateMissing,
		AccessStateExpired,
		AccessStateRefused,
		AccessStateExhausted,
		AccessStateOffline,
		AccessStateUnknown,
	}
}

func (state AccessState) Valid() bool { return slices.Contains(AllAccessStates(), state) }
