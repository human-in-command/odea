package apiv3

import "slices"

type KeyDeliveryMechanism string

const (
	KeyDeliveryToolManaged             KeyDeliveryMechanism = "tool_managed"
	KeyDeliveryPerProcessEnv           KeyDeliveryMechanism = "per_process_env"
	KeyDeliveryUnsupportedSharedDaemon KeyDeliveryMechanism = "unsupported_shared_daemon"
	KeyDeliveryUnsupportedNoAPIKey     KeyDeliveryMechanism = "unsupported_no_api_key"
)

func AllKeyDeliveryMechanisms() []KeyDeliveryMechanism {
	return []KeyDeliveryMechanism{
		KeyDeliveryToolManaged,
		KeyDeliveryPerProcessEnv,
		KeyDeliveryUnsupportedSharedDaemon,
		KeyDeliveryUnsupportedNoAPIKey,
	}
}

func (delivery KeyDeliveryMechanism) Valid() bool {
	return slices.Contains(AllKeyDeliveryMechanisms(), delivery)
}
