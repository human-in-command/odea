package domain

import "odea/shared/apiv3"

type AvailabilityReason = apiv3.AvailabilityReason

const (
	AvailabilitySuspended       = apiv3.AvailabilitySuspended
	AvailabilityKeyUnusable     = apiv3.AvailabilityKeyUnusable
	AvailabilityOffline         = apiv3.AvailabilityOffline
	AvailabilityBusy            = apiv3.AvailabilityBusy
	AvailabilityUnconnected     = apiv3.AvailabilityUnconnected
	AvailabilityToolUnconfirmed = apiv3.AvailabilityToolUnconfirmed
	AvailabilityPaused          = apiv3.AvailabilityPaused
	AvailabilityFull            = apiv3.AvailabilityFull
	// The agents' "preventive" state may come before this one, on purpose: its 5 h threshold drops with running sessions.
	AvailabilityNearlyFull = apiv3.AvailabilityNearlyFull
	AvailabilityUnmeasured = apiv3.AvailabilityUnmeasured
	AvailabilityReady      = apiv3.AvailabilityReady
)
