package domain

import "odea/shared/apiv3"

type AccessState = apiv3.AccessState

const (
	AccessStateReady     = apiv3.AccessStateReady
	AccessStateMissing   = apiv3.AccessStateMissing
	AccessStateExpired   = apiv3.AccessStateExpired
	AccessStateRefused   = apiv3.AccessStateRefused
	AccessStateExhausted = apiv3.AccessStateExhausted
	AccessStateOffline   = apiv3.AccessStateOffline
	AccessStateUnknown   = apiv3.AccessStateUnknown
)

func AllAccessStates() []AccessState { return apiv3.AllAccessStates() }
