package domain

import "odea/shared/apiv3"

type AccessReasonCode = apiv3.AccessReasonCode

const (
	AccessReasonCredentialMissing       = apiv3.AccessReasonCredentialMissing
	AccessReasonKeyRefusedByProvider    = apiv3.AccessReasonKeyRefusedByProvider
	AccessReasonCreditExhausted         = apiv3.AccessReasonCreditExhausted
	AccessReasonMachineNotAllowed       = apiv3.AccessReasonMachineNotAllowed
	AccessReasonMachineOffline          = apiv3.AccessReasonMachineOffline
	AccessReasonNoInjectableTool        = apiv3.AccessReasonNoInjectableTool
	AccessReasonLocalCredentialConflict = apiv3.AccessReasonLocalCredentialConflict
	AccessReasonLoginMissing            = apiv3.AccessReasonLoginMissing
	AccessReasonLoginExpired            = apiv3.AccessReasonLoginExpired
	AccessReasonLoginRefused            = apiv3.AccessReasonLoginRefused
	AccessReasonLocalEndpointOffline    = apiv3.AccessReasonLocalEndpointOffline
	AccessReasonLocalSlotsFull          = apiv3.AccessReasonLocalSlotsFull
	AccessReasonProbeTransientError     = apiv3.AccessReasonProbeTransientError
)

func AllAccessReasonCodes() []AccessReasonCode { return apiv3.AllAccessReasonCodes() }
