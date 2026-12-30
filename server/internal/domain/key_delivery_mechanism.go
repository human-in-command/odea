package domain

import "odea/shared/apiv3"

type KeyDeliveryMechanism = apiv3.KeyDeliveryMechanism

const (
	KeyDeliveryToolManaged             = apiv3.KeyDeliveryToolManaged
	KeyDeliveryPerProcessEnv           = apiv3.KeyDeliveryPerProcessEnv
	KeyDeliveryUnsupportedSharedDaemon = apiv3.KeyDeliveryUnsupportedSharedDaemon
	KeyDeliveryUnsupportedNoAPIKey     = apiv3.KeyDeliveryUnsupportedNoAPIKey
)

func AllKeyDeliveryMechanisms() []KeyDeliveryMechanism { return apiv3.AllKeyDeliveryMechanisms() }
