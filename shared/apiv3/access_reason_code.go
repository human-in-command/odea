package apiv3

import "slices"

type AccessReasonCode string

const (
	AccessReasonCredentialMissing       AccessReasonCode = "credential_missing"
	AccessReasonKeyRefusedByProvider    AccessReasonCode = "key_refused_by_provider"
	AccessReasonCreditExhausted         AccessReasonCode = "credit_exhausted"
	AccessReasonMachineNotAllowed       AccessReasonCode = "machine_not_allowed"
	AccessReasonMachineOffline          AccessReasonCode = "machine_offline"
	AccessReasonNoInjectableTool        AccessReasonCode = "no_injectable_tool"
	AccessReasonLocalCredentialConflict AccessReasonCode = "local_credential_conflict"
	AccessReasonLoginMissing            AccessReasonCode = "login_missing"
	AccessReasonLoginExpired            AccessReasonCode = "login_expired"
	AccessReasonLoginRefused            AccessReasonCode = "login_refused"
	AccessReasonLocalEndpointOffline    AccessReasonCode = "local_endpoint_offline"
	AccessReasonLocalSlotsFull          AccessReasonCode = "local_slots_full"
	AccessReasonProbeTransientError     AccessReasonCode = "probe_transient_error"
)

func AllAccessReasonCodes() []AccessReasonCode {
	return []AccessReasonCode{
		AccessReasonCredentialMissing,
		AccessReasonKeyRefusedByProvider,
		AccessReasonCreditExhausted,
		AccessReasonMachineNotAllowed,
		AccessReasonMachineOffline,
		AccessReasonNoInjectableTool,
		AccessReasonLocalCredentialConflict,
		AccessReasonLoginMissing,
		AccessReasonLoginExpired,
		AccessReasonLoginRefused,
		AccessReasonLocalEndpointOffline,
		AccessReasonLocalSlotsFull,
		AccessReasonProbeTransientError,
	}
}

func (reason AccessReasonCode) Valid() bool { return slices.Contains(AllAccessReasonCodes(), reason) }
